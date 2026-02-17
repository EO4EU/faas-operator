package utils

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DEFAULT_CONSOLE_TIME_FMT = time.TimeOnly
	DEFAULT_JSON_TIME_FMT    = "2006-01-02 15:04:05.000"
	PREFIX_FMT               = "%s %s"
	LOG_SEP                  = " "
	// LOG_FLAGS  = log.LstdFlags
)

type LogRecord struct {
	ID      string    `json:"id"`
	Level   int       `json:"level"`
	Source  string    `json:"source"`
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
}

type LogRecordWrapper struct {
	LogRecord
	Time string `json:"time"`
}

func WrapLogRecord(record *LogRecord, timeFormat string) *LogRecordWrapper {
	return &LogRecordWrapper{
		LogRecord: *record,
		Time:      record.Time.Format(timeFormat),
	}
}

type LogFormatter interface {
	Format(*LogRecord) ([]byte, error)
}

type JSONLogFormatter struct {
	TimeFormat string
}

func NewJSONLogFormatter(timeFormat string) *JSONLogFormatter {
	return &JSONLogFormatter{TimeFormat: timeFormat}
}

func DefaultJSONLogFormatter() *JSONLogFormatter {
	return &JSONLogFormatter{TimeFormat: DEFAULT_JSON_TIME_FMT}
}

func (formatter *JSONLogFormatter) Format(record *LogRecord) ([]byte, error) {
	recordWrapper := WrapLogRecord(record, formatter.TimeFormat)
	return json.Marshal(&recordWrapper)
}

type ConsoleLogFormatter struct {
	Separator  string
	TimeFormat string
	LevelNames []string
}

func NewConsoleLogFormatter(separator string, timeFormat string, levelNames []string) *ConsoleLogFormatter {
	return &ConsoleLogFormatter{
		Separator:  separator,
		TimeFormat: timeFormat,
		LevelNames: levelNames,
	}
}

func DefaultConsoleLogFormatter() *ConsoleLogFormatter {
	levelNames := []string{
		"DBUG",
		"INFO",
		"WARN",
		"FAIL",
		"CRIT",
	}
	return &ConsoleLogFormatter{
		Separator:  " ",
		TimeFormat: DEFAULT_CONSOLE_TIME_FMT,
		LevelNames: levelNames,
	}
}

func (formatter *ConsoleLogFormatter) Format(record *LogRecord) ([]byte, error) {
	levelName := "????"
	if record.Level < len(formatter.LevelNames) {
		levelName = formatter.LevelNames[record.Level]
	}

	result := strings.Join([]string{
		record.Source,
		record.ID,
		levelName,
		record.Time.Format(formatter.TimeFormat),
		record.Message,
	}, formatter.Separator)
	if result[len(result)-1] != '\n' {
		result = result + "\n"
	}

	return []byte(result), nil
}

type LogFilter interface {
	Filter(*LogRecord) bool
}

type LevelLogFilter struct {
	Level int
}

func (filter *LevelLogFilter) Filter(record *LogRecord) bool {
	return record.Level >= filter.Level
}

type SourceLogFilter struct {
	Source string
}

func (filter *SourceLogFilter) Filter(record *LogRecord) bool {
	return record.Source == filter.Source
}

type DummyLogFilter struct{}

func (filter *DummyLogFilter) Filter(record *LogRecord) bool {
	return true
}

type AndLogFilter struct {
	Filters []LogFilter
}

func (filter *AndLogFilter) Filter(record *LogRecord) bool {
	for _, subFilter := range filter.Filters {
		if !subFilter.Filter(record) {
			return false
		}
	}
	return true
}

type OrLogFilter struct {
	Filters []LogFilter
}

func (filter *OrLogFilter) Filter(record *LogRecord) bool {
	for _, subFilter := range filter.Filters {
		if subFilter.Filter(record) {
			return true
		}
	}
	return false
}

type LogFilterFactory struct{}

func (factory LogFilterFactory) Dummy() *DummyLogFilter {
	return &DummyLogFilter{}
}

func (factory LogFilterFactory) Level(level int) *LevelLogFilter {
	return &LevelLogFilter{Level: level}
}

func (factory LogFilterFactory) Source(source string) *SourceLogFilter {
	return &SourceLogFilter{Source: source}
}

func (factory LogFilterFactory) And(filters ...LogFilter) *AndLogFilter {
	return &AndLogFilter{Filters: filters}
}

func (factory LogFilterFactory) Or(filters ...LogFilter) *OrLogFilter {
	return &OrLogFilter{Filters: filters}
}

// func (factory *LogFilterFactory) Dummy()

type LogSink interface {
	Consume(*LogRecord)
}

type RawLogSink struct {
	Filter    LogFilter
	Formatter LogFormatter
	Writers   []io.Writer
}

func NewRawLogSink() *RawLogSink {
	return &RawLogSink{
		Filter:    LogFilterFactory{}.Dummy(),
		Formatter: nil,
		Writers:   make([]io.Writer, 0),
	}
}

func (logSink *RawLogSink) SetFormatter(formatter LogFormatter) *RawLogSink {
	logSink.Formatter = formatter
	return logSink
}

func (logSink *RawLogSink) SetFilter(filter LogFilter) *RawLogSink {
	logSink.Filter = filter
	return logSink
}

func (logSink *RawLogSink) AddWriter(writer io.Writer) *RawLogSink {
	logSink.Writers = append(logSink.Writers, writer)
	return logSink
}

func (logSink *RawLogSink) WriteRecord(record *LogRecord) error {
	if !logSink.Filter.Filter(record) {
		return nil
	}

	formattedRecord, err := logSink.Formatter.Format(record)
	if err != nil {
		return err
	}

	// We try and write to all writers and keep going if there
	// is an error. In the end, we return the last error that
	// occured
	for _, writer := range logSink.Writers {
		_, err = writer.Write(formattedRecord)
	}
	return err
}

func (logSink *RawLogSink) Consume(record *LogRecord) {
	logSink.WriteRecord(record)
}

type MultiLogSink struct {
	Sinks []LogSink
}

func (multiLogSink *MultiLogSink) AddSink(sink LogSink) {
	multiLogSink.Sinks = append(multiLogSink.Sinks, sink)
}

func (multiLogSink *MultiLogSink) Consume(record *LogRecord) {
	for _, logSink := range multiLogSink.Sinks {
		logSink.Consume(record)
	}
}

type Logger struct {
	ID     string
	Source string
	sink   *MultiLogSink
}

func NewLogger(id, source string, sink *MultiLogSink) *Logger {
	return &Logger{
		ID:     id,
		Source: source,
		sink:   sink,
	}
}

func (logger *Logger) Write(record *LogRecord) {
	logger.sink.Consume(record)
}

func (logger *Logger) WriteJSON(recordBytes []byte) {
	var record LogRecord
	if err := json.Unmarshal(recordBytes, &record); err != nil {
		return
	}

	logger.Write(&record)
}

func (logger *Logger) Log(level int, message string) {
	record := LogRecord{
		ID:      logger.ID,
		Source:  logger.Source,
		Level:   level,
		Time:    time.Now(),
		Message: message,
	}
	logger.Write(&record)
}

func (logger *Logger) Logf(level int, format string, args ...any) {
	logger.Log(level, fmt.Sprintf(format, args...))
}

func (logger *Logger) Debug(format string, args ...any) {
	logger.Logf(0, format, args...)
}

func (logger *Logger) Info(format string, args ...any) {
	logger.Logf(1, format, args...)
}

func (logger *Logger) Warn(format string, args ...any) {
	logger.Logf(2, format, args...)
}

func (logger *Logger) Fail(format string, args ...any) {
	logger.Logf(3, format, args...)
}

func (logger *Logger) Crit(format string, args ...any) {
	logger.Logf(4, format, args...)
}

type LoggerFactory struct {
	Sink    *MultiLogSink
	LogDir  string
	closers []io.Closer
}

func NewLoggerFactory() *LoggerFactory {
	return &LoggerFactory{
		Sink:    &MultiLogSink{Sinks: make([]LogSink, 0)},
		LogDir:  "",
		closers: make([]io.Closer, 0),
	}
}

func (factory *LoggerFactory) SetLogDir(logDir string) *LoggerFactory {
	factory.LogDir = logDir
	return factory
}

func (factory *LoggerFactory) Close() error {
	var finalErr error
	for _, closer := range factory.closers {
		if err := closer.Close(); err != nil {
			finalErr = err
		}
	}
	return finalErr
}

func (factory *LoggerFactory) AddSink(logSink LogSink) *LoggerFactory {
	factory.Sink.AddSink(logSink)
	return factory
}

func (factory *LoggerFactory) NewLogger(id, source string) *Logger {
	return NewLogger(id, source, factory.Sink)
}

func (factory *LoggerFactory) AddCloser(closer io.Closer) *LoggerFactory {
	factory.closers = append(factory.closers, closer)
	return factory
}

func (factory *LoggerFactory) File(fileName string) (*os.File, error) {
	filePath := fileName
	if !filepath.IsAbs(fileName) {
		filePath = filepath.Join(factory.LogDir, fileName)
	}

	parent := filepath.Dir(filePath)
	if err := os.MkdirAll(parent, 0777); err != nil {
		return nil, err
	}

	result, err := os.Create(filePath)
	if err == nil {
		factory.AddCloser(result)
	}
	return result, err
}

type ThreadSafeWriter struct {
	mux    sync.Mutex
	writer io.Writer
}

func NewThreadSafeWriter(writer io.Writer) *ThreadSafeWriter {
	return &ThreadSafeWriter{writer: writer}
}

func (writer *ThreadSafeWriter) Write(p []byte) (int, error) {
	writer.mux.Lock()
	defer writer.mux.Unlock()

	return writer.writer.Write(p)
}

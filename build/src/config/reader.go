package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Getter interface {
	Get([]string) (string, error)
}

type FileGetter struct {
	Root string
}

func NewFileGetter(root string) *FileGetter {
	return &FileGetter{Root: root}
}

func (getter *FileGetter) Get(keys []string) (string, error) {
	path := filepath.Join(getter.Root, filepath.Join(keys...))
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), err
}

type EnvGetter struct{}

func NewEnvGetter() *EnvGetter {
	return &EnvGetter{}
}

func (getter *EnvGetter) Get(keys []string) (string, error) {
	name := strings.ToUpper(strings.Join(keys, "_"))
	val, ok := os.LookupEnv(name)
	if !ok {
		return "", errors.New(fmt.Sprintf(
			"Could not find environment variable \"%s\"", name))
	}
	return val, nil
}

type MapGetter struct {
	Data  map[string]string
	Delim string
}

func NewMapGetter(data map[string]string, delim string) *MapGetter {
	return &MapGetter{Data: data, Delim: delim}
}

func NewEmptyMapGetter(delim string) *MapGetter {
	return &MapGetter{
		Data:  make(map[string]string),
		Delim: delim,
	}
}

func (getter *MapGetter) Get(keys []string) (string, error) {
	key := strings.Join(keys, getter.Delim)
	if result, ok := getter.Data[key]; ok {
		return result, nil
	}
	return "", errors.New(fmt.Sprintf(
		"Key \"%s\" does not exist in data", key))
}

type MultiGetter struct {
	Getters []Getter
}

func NewMultiGetter() *MultiGetter {
	return &MultiGetter{Getters: make([]Getter, 0)}
}

func (reader *MultiGetter) AddGetter(getter Getter) {
	reader.Getters = append(reader.Getters, getter)
}

func (reader *MultiGetter) Get(keys []string) (string, error) {
	allErrors := make([]string, 0, len(reader.Getters))
	for _, getter := range reader.Getters {
		result, err := getter.Get(keys)
		if err != nil {
			allErrors = append(allErrors, err.Error())
		} else {
			return result, nil
		}
	}

	keyName := strings.Join(keys, ".")
	errorBlurb := strings.Join(allErrors, "; ")
	return "", errors.New(fmt.Sprintf(
		"Failed to fill config key \"%s\": %s", keyName, errorBlurb))
}

type NameGetter struct {
	Getters map[string]Getter
}

func (getter *NameGetter) Get(keys []string) (string, error) {
	if len(keys) < 2 {
		return "", errors.New("Key needs at least 2 elements")
	}

	head, tail := keys[0], keys[1:]
	if inner, ok := getter.Getters[head]; ok {
		return inner.Get(tail)
	} else {
		return "", errors.New(fmt.Sprintf("Unknown path \"%s\"", head))
	}
}

type ConfigReader struct {
	Getter Getter
}

func NewConfigReader(getter Getter) *ConfigReader {
	return &ConfigReader{Getter: getter}
}

func (reader *ConfigReader) Get(keys []string) (string, error) {
	return reader.Getter.Get(keys)
}

func (reader *ConfigReader) GetString(keys ...string) (string, error) {
	return reader.Get(keys)
}

func (reader *ConfigReader) GetStringOr(defaultVal string, keys ...string) string {
	if val, err := reader.GetString(keys...); err == nil {
		return val
	}
	return defaultVal
}

func (reader *ConfigReader) GetInt(keys ...string) (int, error) {
	stringVal, err := reader.GetString(keys...)
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(stringVal)
}

func (reader *ConfigReader) GetIntOr(defaultVal int, keys ...string) int {
	if val, err := reader.GetInt(keys...); err == nil {
		return val
	}
	return defaultVal
}

func (reader *ConfigReader) GetBool(keys ...string) (bool, error) {
	stringVal, err := reader.GetString(keys...)
	if err != nil {
		return false, err
	}

	fixedStringVal := strings.ToLower(strings.TrimSpace(stringVal))
	switch fixedStringVal {
	case "true", "t", "yes":
		return true, nil
	case "false", "f", "no":
		return false, nil
	default:
		return false, errors.New(fmt.Sprintf(
			"String \"%s\" cannot be interpreted as boolean", stringVal))
	}
}

func (reader *ConfigReader) GetBoolOr(defaultVal bool, keys ...string) bool {
	if val, err := reader.GetBool(keys...); err == nil {
		return val
	}
	return defaultVal
}

func (reader *ConfigReader) GetJSON(result any, keys ...string) error {
	jsonString, err := reader.Get(keys)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(jsonString), result)
}

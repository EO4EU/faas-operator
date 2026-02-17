package utils

import (
	"encoding/base64"
	"math/rand"
	"sort"
	"strings"
	"time"
)

const (
	RANDOM_STRING_CHARS = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890!@#$%^&*()[]{}-_+=~"
)

func StringIsIn(newItem string, items []string) bool {
	for _, item := range items {
		if newItem == item {
			return true
		}
	}
	return false
}

func FindStringIdx(newItem string, items []string) (int, bool) {
	for idx, item := range items {
		if newItem == item {
			return idx, true
		}
	}
	return -1, false
}

func CloneAndAppendString(items []string, newItem string) []string {
	result := make([]string, len(items)+1)
	for idx, item := range items {
		result[idx] = strings.Clone(item)
	}
	result[len(items)] = newItem
	return result
}

func IntIsIn(newItem int, items []int) bool {
	for _, item := range items {
		if newItem == item {
			return true
		}
	}
	return false
}

func CloneAndAppendInt(items []int, newItem int) []int {
	result := make([]int, len(items)+1)
	for idx, item := range items {
		result[idx] = item
	}
	result[len(items)] = newItem
	return result
}

// Merges (concatenates) the inner slices until the outer slice is
// of the desired length or lower. We make sure that none of the
// inner slices are split!
func MergeStringSlices(sliceOfSlices [][]string, maxLen int) [][]string {
	if len(sliceOfSlices) <= maxLen {
		return sliceOfSlices
	}

	if len(sliceOfSlices)%2 != 0 {
		lastIdx := len(sliceOfSlices) - 1
		head, tail := sliceOfSlices[:lastIdx], sliceOfSlices[lastIdx]
		return append(MergeStringSlices(head, maxLen), tail)
	}

	// We merge inner slices in PAIRS: At this point in the function,
	// we know the length of the outer slice is even, thus 2 * idx
	result := make([][]string, len(sliceOfSlices)/2)
	for idx, _ := range result {
		first := sliceOfSlices[2*idx]
		second := sliceOfSlices[2*idx+1]
		result[idx] = append(first, second...) // concatenation
	}

	// If the result is still too large, this will
	// reduce it again
	return MergeStringSlices(result, maxLen)
}

func B64ToString(input []byte) (string, error) {
	encoding := base64.StdEncoding
	result := make([]byte, encoding.DecodedLen(len(input)))
	_, err := encoding.Decode(result, input)
	if err != nil {
		return "", err
	}
	return string(result), nil
}

func StringToB64(input string) []byte {
	encoding := base64.StdEncoding
	result := make([]byte, encoding.EncodedLen(len(input)))
	encoding.Encode(result, []byte(input))
	return result
}

func StringToB64String(input string) string {
	return string(StringToB64(input))
}

func GenerateRandomString(length int) string {
	generator := rand.New(rand.NewSource(time.Now().UnixNano()))
	result := make([]byte, length)
	for idx, _ := range result {
		result[idx] = RANDOM_STRING_CHARS[generator.Intn(len(RANDOM_STRING_CHARS))]
	}

	return string(result)
}

func GenerateRandomStringB64(length int) []byte {
	randomString := GenerateRandomString(length)
	return StringToB64(randomString)
}

func SortIndicesByWeight(indices []int, weights []float64) []int {
	sort.Slice(indices, func(i, j int) bool {
		return weights[indices[i]] < weights[indices[j]]
	})

	return indices
}

func SortByWeight(weights []float64) []int {
	indices := make([]int, len(weights))
	for idx := range indices {
		indices[idx] = idx
	}

	return SortIndicesByWeight(indices, weights)
}

func GetArgMin(weights []float64) int {
	if len(weights) <= 0 {
		return -1
	}

	minimum := weights[0]
	argMin := 0
	for idx, weight := range weights[1:] {
		if weight < minimum {
			minimum = weight
			argMin = idx + 1
		}
	}
	return argMin
}

func GroupByWeight[T any](items []T, weights []float64, maxOutputLength int) [][]T {
	if len(items) <= maxOutputLength {
		// In this case, we make trivial groups which contain only one item
		result := make([][]T, len(items))
		for idx, _ := range result {
			result[idx] = make([]T, 1)
			result[idx][0] = items[idx]
		}
		return result
	}

	// Otherwise, we have to put some items in the same group
	result := make([][]T, maxOutputLength)
	for idx := range result {
		expectedGroupLength := int((len(items)-maxOutputLength)/maxOutputLength) + 1
		result[idx] = make([]T, 1, expectedGroupLength)
	}
	resultWeights := make([]float64, maxOutputLength)

	// NOTE: Ascending by weight
	ascendingIndices := SortByWeight(weights)
	for idx := range result {
		itemIdx := ascendingIndices[idx]
		result[idx][0] = items[itemIdx]
		resultWeights[idx] = weights[itemIdx]
	}

	// TODO: We could probably do something smart here given the initial
	// state of the result is sorted, but I couldn't think of an easier
	// solution than just looking for the new argMin every time
	for _, itemIdx := range ascendingIndices[maxOutputLength:] {
		resultIdx := GetArgMin(resultWeights)

		result[resultIdx] = append(result[resultIdx], items[itemIdx])
		resultWeights[resultIdx] += weights[itemIdx]
	}

	return result
}

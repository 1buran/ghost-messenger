package domain

import "strconv"

const (
	kilobyte = 1e3
	megabyte = 1e6
	gigabyte = 1e9
)

// FileSize formats size in bytes as a short human-readable string using
// decimal units up to gigabytes.
func FileSize(size int64) string {
	switch {
	case size >= gigabyte:
		return sizeLabel(size, gigabyte, "GB")
	case size >= megabyte:
		return sizeLabel(size, megabyte, "MB")
	case size >= kilobyte:
		return sizeLabel(size, kilobyte, "KB")
	default:
		return strconv.FormatInt(size, 10) + " B"
	}
}

func sizeLabel(size int64, unit float64, suffix string) string {
	return strconv.FormatFloat(float64(size)/unit, 'f', 2, 64) + " " + suffix
}

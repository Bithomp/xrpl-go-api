package models

// HasFlag reports whether any bit in mask is set in flags.
func HasFlag(flags, mask uint32) bool {
	return flags&mask != 0
}

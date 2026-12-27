// Package nametext holds the rule for characters that names of hosts, folders, rules and channels may not contain.
package nametext

import "unicode"

// Hidden reports whether text holds a character that cannot be seen and changes how the text around it is read: a
// control character such as a line break, a line or paragraph separator, or a character that overrides the writing
// direction. Such a name can split the title of a message or show another name than the one that is saved. Marks that
// scripts and emoji need, such as the zero width joiner, are fine.
func Hidden(text string) bool {
	for _, r := range text {
		switch {
		case unicode.IsControl(r), r == '\u2028', r == '\u2029':
			return true
		case r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
			return true
		}
	}
	return false
}

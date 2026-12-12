package arbaso

// StripJSONComments removes "//" line comments from data before JSON
// parsing, so config files can be commented. Comments are only
// recognized outside of string literals, so a "//" inside a quoted
// string (eg. a URL) is left untouched.
func StripJSONComments(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '/' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				out = append(out, data[i]) // keep the newline
			}
			continue
		}
		out = append(out, c)
	}
	return out
}

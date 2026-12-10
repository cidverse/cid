package executable

import "strings"

// WithImagePrefix returns the candidates with the image repository prefix `from` replaced by `to`
func WithImagePrefix(candidates []Executable, from string, to string) []Executable {
	from = strings.TrimSuffix(from, "/") + "/"
	to = strings.TrimSuffix(to, "/") + "/"
	if from == to {
		return candidates
	}

	result := make([]Executable, len(candidates))
	for i, c := range candidates {
		switch cc := c.(type) {
		case ContainerCandidate:
			cc.Image = replaceImagePrefix(cc.Image, from, to)
			result[i] = cc
		case *ContainerCandidate:
			copied := *cc
			copied.Image = replaceImagePrefix(copied.Image, from, to)
			result[i] = &copied
		default:
			result[i] = c
		}
	}
	return result
}

func replaceImagePrefix(image string, from string, to string) string {
	if rest, ok := strings.CutPrefix(image, from); ok {
		return to + rest
	}
	return image
}

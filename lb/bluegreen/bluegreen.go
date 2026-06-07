package bluegreen

import (
	"fmt"
)

type Color uint32

const (
	Blue  Color = 0
	Green Color = 1
	Error Color = 2
)

func (c Color) Opposite() Color {
	if c == Blue {
		return Green
	}
	return Blue
}

func (c Color) String() string {
	switch c {
	case Blue:
		return "blue"
	case Green:
		return "green"
	case Error:
		return "error"
	default:
		return "unknown"
	}
}

func ParseColor(val string) (Color, error) {
	switch val {
	case "blue":
		return Blue, nil
	case "green":
		return Green, nil
	default:
		return 2, fmt.Errorf("unknown color: %s", val)
	}
}

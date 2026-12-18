package gosource

import (
	"github.com/benoitkugler/gomacro/generator/dart/test/gosource/other"
)

type House struct {
	Owner other.RoomID
}

type Hotel struct {
	Rooms []other.RoomID
}

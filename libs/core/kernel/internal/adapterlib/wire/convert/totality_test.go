package convert

import (
	"errors"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Every value of every enum this file converts maps to a defined result.
//
// The values are enumerated from the schema, so a value added there fails this
// test and is not silently ignored.

func TestEveryModeCrossesBothWays(t *testing.T) {
	testsupport.RoundTrip(t, ConvertModeFromWire, ConvertModeToWire)
}

func TestEveryRoleCrossesBothWays(t *testing.T) {
	testsupport.RoundTrip(t, func(role v1.Role) domain.LinkRole {
		read, _ := ConvertRoleFromWire(role)
		return read
	}, ConvertRoleToWire)
	testsupport.CheckHandled(t, func(role v1.Role) bool {
		_, named := ConvertRoleFromWire(role)
		return named
	})
}

func TestEveryMarkerCrossesBothWays(t *testing.T) {
	testsupport.RoundTrip(t, func(marker v1.Marker) domain.LinkMarker {
		read, _ := ConvertMarkerFromWire(marker)
		return read
	}, ConvertMarkerToWire)
	testsupport.CheckHandled(t, func(marker v1.Marker) bool {
		_, named := ConvertMarkerFromWire(marker)
		return named
	})
}

func TestAConnectionCrossesTheWireWithBothSides(t *testing.T) {
	c := domain.Connection{
		A: "a.md", B: "b.md",
		AB: &domain.Side{Role: domain.RoleParent, Type: "requires", Note: "why", Label: "l", Marker: domain.MarkerArrow},
	}

	back, err := ConvertConnectionFromWire(ConvertConnectionToWire(c))

	if err != nil {
		t.Fatal(err)
	}
	if back.A != c.A || back.B != c.B || back.BA != nil || back.AB == nil || *back.AB != *c.AB {
		t.Errorf("back = %+v", back)
	}
}

func TestASideNamingNoRoleIsRefused(t *testing.T) {
	_, err := ConvertConnectionFromWire(&v1.NoteConnection{
		First: "a.md", Second: "b.md", FirstSide: &v1.NoteConnectionSide{},
	})
	if !errors.Is(err, ErrBadWireValue) {
		t.Errorf("err = %v, want ErrBadWireValue", err)
	}
}

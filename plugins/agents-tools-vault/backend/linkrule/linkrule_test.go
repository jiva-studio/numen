package linkrule_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/linkrule"
)

func TestCheckWritable(t *testing.T) {
	t.Run("accepts known role with writable marker", func(t *testing.T) {
		for _, role := range []domain.LinkRole{
			domain.RoleParent,
			domain.RoleChild,
			domain.RoleJump,
			domain.RoleRef,
			domain.RoleAttachment,
		} {
			link := domain.Link{Role: role, Marker: domain.MarkerNone}
			if err := linkrule.CheckWritable(link); err != nil {
				t.Errorf("CheckWritable(role=%q) = %v, want nil", role, err)
			}
		}
	})

	t.Run("rejects unknown role", func(t *testing.T) {
		err := linkrule.CheckWritable(domain.Link{Role: domain.LinkRole("bogus"), Marker: domain.MarkerNone})
		if err == nil {
			t.Fatal("expected error for unknown role")
		}
		if !strings.Contains(err.Error(), `invalid role "bogus"`) {
			t.Fatalf("error = %q, want invalid role message", err.Error())
		}
	})

	t.Run("rejects empty role", func(t *testing.T) {
		err := linkrule.CheckWritable(domain.Link{Role: "", Marker: domain.MarkerNone})
		if err == nil {
			t.Fatal("expected error for empty role")
		}
		if !strings.Contains(err.Error(), `invalid role ""`) {
			t.Fatalf("error = %q, want invalid role message", err.Error())
		}
	})

	t.Run("rejects unwritable marker", func(t *testing.T) {
		err := linkrule.CheckWritable(domain.Link{Role: domain.RoleRef, Marker: domain.LinkMarker("unsupported")})
		if err == nil {
			t.Fatal("expected error for unwritable marker")
		}
		if !strings.Contains(err.Error(), `invalid marker "unsupported"`) {
			t.Fatalf("error = %q, want invalid marker message", err.Error())
		}
	})
}

func TestCheckRole(t *testing.T) {
	t.Run("accepts empty and known roles", func(t *testing.T) {
		for _, role := range []domain.LinkRole{
			"",
			domain.RoleParent,
			domain.RoleChild,
			domain.RoleJump,
			domain.RoleRef,
			domain.RoleAttachment,
		} {
			if err := linkrule.CheckRole(role); err != nil {
				t.Errorf("CheckRole(%q) = %v, want nil", role, err)
			}
		}
	})

	t.Run("rejects unknown role", func(t *testing.T) {
		err := linkrule.CheckRole(domain.LinkRole("sibling"))
		if err == nil {
			t.Fatal("expected error for unknown role")
		}
		if !strings.Contains(err.Error(), `invalid role "sibling"`) {
			t.Fatalf("error = %q, want invalid role message", err.Error())
		}
	})
}

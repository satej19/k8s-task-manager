package validator

import (
	"strings"
	"testing"

	"github.com/satej19/k8s-task-manager/internal/model"
)

func TestValidateUUID(t *testing.T) {
	if err := ValidateUUID("550e8400-e29b-41d4-a716-446655440000", "id"); err != nil {
		t.Fatalf("valid UUID returned error: %v", err)
	}
	if err := ValidateUUID("not-a-uuid", "id"); err == nil {
		t.Fatal("invalid UUID returned nil error")
	}
}

func TestValidateTaskFields(t *testing.T) {
	title, err := ValidateTaskTitle("  Write tests  ")
	if err != nil || title != "Write tests" {
		t.Fatalf("ValidateTaskTitle = %q, %v", title, err)
	}
	if _, err := ValidateTaskTitle("   "); err == nil {
		t.Fatal("blank title should fail")
	}
	if _, err := ValidateTaskTitle(strings.Repeat("a", 201)); err == nil {
		t.Fatal("over-long title should fail")
	}
	if err := ValidateTaskDescription(strings.Repeat("b", 5001)); err == nil {
		t.Fatal("over-long description should fail")
	}
	if _, err := ValidateTaskStatus("unknown", false); err == nil {
		t.Fatal("invalid status should fail")
	}
	if _, err := ValidateTaskPriority("urgent", false); err == nil {
		t.Fatal("invalid priority should fail")
	}
}

func TestValidateTaskFilterDefaultsAndBounds(t *testing.T) {
	got, err := ValidateTaskFilter(model.TaskFilter{})
	if err != nil {
		t.Fatalf("ValidateTaskFilter() error = %v", err)
	}
	if got.Page != DefaultPage || got.Limit != DefaultLimit || got.SortBy != DefaultSortBy || got.SortOrder != DefaultSortOrder {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	if _, err := ValidateTaskFilter(model.TaskFilter{Limit: 101}); err == nil {
		t.Fatal("limit > 100 should fail")
	}
	if _, err := ValidateTaskFilter(model.TaskFilter{SortBy: "password_hash"}); err == nil {
		t.Fatal("invalid sort_by should fail")
	}
	if _, err := ValidateTaskFilter(model.TaskFilter{SortOrder: "sideways"}); err == nil {
		t.Fatal("invalid sort_order should fail")
	}
}

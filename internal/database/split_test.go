package database

import "testing"

func TestSplitSQL(t *testing.T) {
	input := `
-- header
CREATE TABLE users (id uuid, note text);
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.note = 'a;b';
    RETURN NEW;
END;
$$;
/* trailing comment */
`
	got, err := splitSQL(input)
	if err != nil {
		t.Fatalf("splitSQL() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %#v", len(got), got)
	}
	if !stringsContains(got[1], "NEW.note = 'a;b'") {
		t.Fatalf("function body was split: %s", got[1])
	}
}

func TestSplitSQLRejectsUnterminatedLiteral(t *testing.T) {
	if _, err := splitSQL("SELECT 'ab;"); err == nil {
		t.Fatal("splitSQL() error = nil, want unterminated literal")
	}
}

func stringsContains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && contains(s, sub)))
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

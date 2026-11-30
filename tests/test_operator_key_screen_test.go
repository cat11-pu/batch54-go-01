package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-b-04"
)

func testSchema() impl.Schema {
	return impl.Schema{Fields: map[string]impl.FieldSpec{
		"age":    {Kind: "int", Ops: []string{"$gt"}},
		"role":   {Kind: "string"},
		"status": {Kind: "string"},
		"active": {Kind: "bool"},
		"meta":   {Kind: "object"},
	}}
}

func TestScreenRejectsNilDocument(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(nil); !errors.Is(err, impl.ErrInvalidDocument) {
		t.Fatalf("nil document: want ErrInvalidDocument, got %v", err)
	}
	if _, err := s.Screen(map[string]any{}); !errors.Is(err, impl.ErrInvalidDocument) {
		t.Fatalf("empty document: want ErrInvalidDocument, got %v", err)
	}
}

func TestScreenRejectsUnknownField(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"nickname": "x"}); !errors.Is(err, impl.ErrUnknownField) {
		t.Fatalf("want ErrUnknownField, got %v", err)
	}
	paths := s.Explain()
	if len(paths) == 0 || paths[len(paths)-1] != "nickname" {
		t.Fatalf("Explain() = %v, want last path nickname", paths)
	}
}

func TestScreenCollectsEqualityClausesSorted(t *testing.T) {
	s := impl.NewScreener(testSchema())
	qf, err := s.Screen(map[string]any{"role": "admin", "age": 42})
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	if len(qf.Clauses) != 2 {
		t.Fatalf("clauses = %+v, want 2", qf.Clauses)
	}
	if qf.Clauses[0].Path != "age" || qf.Clauses[0].Op != "$eq" || qf.Clauses[0].Value != "42" {
		t.Fatalf("clause[0] = %+v, want age $eq 42", qf.Clauses[0])
	}
	if qf.Clauses[1].Path != "role" || qf.Clauses[1].Op != "$eq" || qf.Clauses[1].Value != "admin" {
		t.Fatalf("clause[1] = %+v, want role $eq admin", qf.Clauses[1])
	}
}

func TestScreenCollectsOperatorClause(t *testing.T) {
	s := impl.NewScreener(testSchema())
	qf, err := s.Screen(map[string]any{"age": map[string]any{"$gt": 18}})
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	if len(qf.Clauses) != 1 {
		t.Fatalf("clauses = %+v, want 1", qf.Clauses)
	}
	clause := qf.Clauses[0]
	if clause.Path != "age" || clause.Op != "$gt" || clause.Value != "18" {
		t.Fatalf("clause = %+v, want age $gt 18", clause)
	}
}

func TestScreenRejectsUndeclaredOperator(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"age": map[string]any{"$lt": 5}}); !errors.Is(err, impl.ErrOperatorNotAllowed) {
		t.Fatalf("want ErrOperatorNotAllowed, got %v", err)
	}
	paths := s.Explain()
	if len(paths) == 0 || paths[len(paths)-1] != "age.$lt" {
		t.Fatalf("Explain() = %v, want last path age.$lt", paths)
	}
}

func TestScreenRejectsWrongScalarType(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"role": 42}); !errors.Is(err, impl.ErrTypeConfusion) {
		t.Fatalf("want ErrTypeConfusion, got %v", err)
	}
	if _, err := s.Screen(map[string]any{"active": "yes"}); !errors.Is(err, impl.ErrTypeConfusion) {
		t.Fatalf("bool field with string: want ErrTypeConfusion, got %v", err)
	}
}

func TestCheckTypeAcceptsIntegralNumbers(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if err := s.CheckType("age", int64(3)); err != nil {
		t.Fatalf("int64: %v", err)
	}
	if err := s.CheckType("age", float64(3)); err != nil {
		t.Fatalf("float64: %v", err)
	}
	if err := s.CheckType("age", "3"); !errors.Is(err, impl.ErrTypeConfusion) {
		t.Fatalf("string for int: want ErrTypeConfusion, got %v", err)
	}
}

func TestAllowedOpUsesSchemaSnapshot(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if !s.AllowedOp("age", "$gt") {
		t.Fatal("age.$gt should be allowed")
	}
	if s.AllowedOp("age", "$lt") {
		t.Fatal("age.$lt should not be allowed")
	}
	if s.AllowedOp("ghost", "$eq") {
		t.Fatal("unknown field must not allow any operator")
	}
}

func TestScreenRejectsEmptyOperatorObject(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"age": map[string]any{}}); !errors.Is(err, impl.ErrInvalidDocument) {
		t.Fatalf("want ErrInvalidDocument, got %v", err)
	}
}

func TestScreenCollectsLogicOperatorClauses(t *testing.T) {
	s := impl.NewScreener(testSchema())
	qf, err := s.Screen(map[string]any{"$or": []any{
		map[string]any{"status": "active"},
		map[string]any{"role": "admin"},
	}})
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	if len(qf.Clauses) != 2 {
		t.Fatalf("clauses = %+v, want 2", qf.Clauses)
	}
	if qf.Clauses[0].Path != "$or[0].status" || qf.Clauses[0].Value != "active" {
		t.Fatalf("clause[0] = %+v, want $or[0].status active", qf.Clauses[0])
	}
	if qf.Clauses[1].Path != "$or[1].role" || qf.Clauses[1].Value != "admin" {
		t.Fatalf("clause[1] = %+v, want $or[1].role admin", qf.Clauses[1])
	}
}

func TestScreenRejectsEmptyLogicBranches(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"$or": []any{}}); !errors.Is(err, impl.ErrInvalidDocument) {
		t.Fatalf("empty branches: want ErrInvalidDocument, got %v", err)
	}
	if _, err := s.Screen(map[string]any{"$and": []any{"age"}}); !errors.Is(err, impl.ErrInvalidDocument) {
		t.Fatalf("non-map branch: want ErrInvalidDocument, got %v", err)
	}
}

func TestScreenRejectsNodeBudget(t *testing.T) {
	s := impl.NewScreener(testSchema(), impl.Budget(3))
	doc := map[string]any{"role": "admin", "status": "active", "age": map[string]any{"$gt": 1}}
	if _, err := s.Screen(doc); !errors.Is(err, impl.ErrNodeBudget) {
		t.Fatalf("want ErrNodeBudget, got %v", err)
	}
}

func TestScreenRejectsDepthOverLimit(t *testing.T) {
	s := impl.NewScreener(testSchema())
	var doc map[string]any = map[string]any{"age": 1}
	for i := 0; i < 12; i++ {
		doc = map[string]any{"$and": []any{doc}}
	}
	if _, err := s.Screen(doc); !errors.Is(err, impl.ErrDepthExceeded) {
		t.Fatalf("want ErrDepthExceeded, got %v", err)
	}
}

func TestScreenCollectsBoolEquality(t *testing.T) {
	s := impl.NewScreener(testSchema())
	qf, err := s.Screen(map[string]any{"active": true})
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	if len(qf.Clauses) != 1 {
		t.Fatalf("clauses = %+v, want 1", qf.Clauses)
	}
	clause := qf.Clauses[0]
	if clause.Path != "active" || clause.Op != "$eq" || clause.Value != "true" {
		t.Fatalf("clause = %+v, want active $eq true", clause)
	}
}

func TestScreenExplainReportsProcessedPaths(t *testing.T) {
	s := impl.NewScreener(testSchema())
	if _, err := s.Screen(map[string]any{"role": "admin", "age": 42}); err != nil {
		t.Fatalf("Screen: %v", err)
	}
	paths := s.Explain()
	if len(paths) != 2 || paths[0] != "age" || paths[1] != "role" {
		t.Fatalf("Explain() = %v, want [age role]", paths)
	}
	s.Reset()
	if got := s.Explain(); len(got) != 0 {
		t.Fatalf("Explain() after Reset = %v, want empty", got)
	}
}

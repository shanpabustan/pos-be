package authz

import (
	"context"
	"testing"

	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/google/uuid"
)

func TestRequireLocation(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	scoped := reqctx.With(context.Background(), &reqctx.RequestContext{LocationScope: "{" + a.String() + "," + b.String() + "}"})
	if err := RequireLocation(scoped, a); err != nil {
		t.Fatal("a should be in scope")
	}
	if err := RequireLocation(scoped, b); err != nil {
		t.Fatal("b should be in scope")
	}
	if err := RequireLocation(scoped, c); err == nil {
		t.Fatal("c must be out of scope")
	}

	all := reqctx.With(context.Background(), &reqctx.RequestContext{LocationScope: "*"})
	if err := RequireLocation(all, c); err != nil {
		t.Fatal("'*' sees every location")
	}

	none := reqctx.With(context.Background(), &reqctx.RequestContext{LocationScope: ""})
	if err := RequireLocation(none, a); err == nil {
		t.Fatal("empty scope must fail closed")
	}
	if err := RequireLocation(context.Background(), a); err == nil {
		t.Fatal("no request context must fail closed")
	}
}

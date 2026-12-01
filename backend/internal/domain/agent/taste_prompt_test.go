package agent_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
)

// One taste store: the chat prompt states the household's taste from the
// taste model and the never foods (no profile preferences any more); an
// empty taste writes nothing.
func TestRenderTaste(t *testing.T) {
	assert.Empty(t, agent.RenderTaste(agent.Taste{}))
	got := agent.RenderTaste(agent.Taste{Love: []string{"thai", "spicy"}, Never: []string{"Peanuts"}})
	assert.Contains(t, got, "- loves: thai, spicy\n")
	assert.Contains(t, got, "- never eats: Peanuts\n")
	assert.NotContains(t, got, "rather not have")
}

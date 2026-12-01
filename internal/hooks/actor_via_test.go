package hooks

import (
	"encoding/json"
	"strings"
	"testing"

	"GoTodo/internal/extensions"
)

func TestEventVarsCarryActorVia(t *testing.T) {
	vars := eventVars(Event{Type: EventTaskCommented, TaskID: 5, ActorID: 3, ActorVia: ActorViaLocalAgent}, nil, "ada")
	if vars["actor"] != "ada" || vars["actor_via"] != ActorViaLocalAgent {
		t.Fatalf("vars actor=%q actor_via=%q", vars["actor"], vars["actor_via"])
	}
	if got := eventVars(Event{Type: EventTaskCommented, TaskID: 5, ActorID: 3}, nil, "ada")["actor_via"]; got != "" {
		t.Fatalf("direct change actor_via=%q", got)
	}
}

func TestMessageTextNamesTheAgent(t *testing.T) {
	tmpl := "{actor} commented on {name}"
	vars := map[string]string{"actor": "ada", "name": "Ship", "actor_via": ActorViaLocalAgent}
	if got := Interpolate(tmpl, messageVars(vars)); got != "ada (via AI agent) commented on Ship" {
		t.Fatalf("message = %q", got)
	}
	// Structured fields keep the plain name: messageVars doesn't touch vars.
	if vars["actor"] != "ada" {
		t.Fatalf("vars mutated: %q", vars["actor"])
	}
	vars["actor_via"] = ""
	if got := Interpolate(tmpl, messageVars(vars)); got != "ada commented on Ship" {
		t.Fatalf("direct message = %q", got)
	}
	// No actor name (system events): nothing to mark.
	if got := messageVars(map[string]string{"actor_via": ActorViaLocalAgent})["actor"]; got != "" {
		t.Fatalf("empty actor became %q", got)
	}
}

func TestWebhookJSONMarksActorVia(t *testing.T) {
	vars := map[string]string{"actor": "ada", "actor_id": "3", "actor_via": ActorViaLocalAgent, "id": "5", "task": "Ship"}
	raw, err := marshalWebhookPayload(extensions.DeliveryHTTPWebhook, extensions.DeliveryFormatJSON, "hi", "task.commented", vars)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Actor       string `json:"actor"`
		ActorDetail struct {
			Name string `json:"name"`
			Via  string `json:"via"`
		} `json:"actor_detail"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.Actor != "ada" || body.ActorDetail.Name != "ada" || body.ActorDetail.Via != ActorViaLocalAgent {
		t.Fatalf("body = %s", raw)
	}

	delete(vars, "actor_via")
	raw, err = marshalWebhookPayload(extensions.DeliveryHTTPWebhook, extensions.DeliveryFormatJSON, "hi", "task.commented", vars)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"via"`) {
		t.Fatalf("direct change has via: %s", raw)
	}
}

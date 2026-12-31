package route

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
	"time"

	dao "teachat/DAO"
)

func TestHostAppealsTemplateRendersPending(t *testing.T) {
	tmpl, err := template.ParseFiles("../templates/host.appeals.go.html")
	if err != nil {
		t.Fatal(err)
	}
	data := struct {
		SessUser dao.User
		Items    []dao.HostAppealView
	}{
		Items: []dao.HostAppealView{{
			Appeal: dao.HostAppeal{
				AppealKind: dao.HostAppealKindPunishment,
				TargetUuid: "punish-uuid-1",
				Statement:  "我认为处罚过重",
				CreatedAt:  time.Now(),
			},
			AppellantName: "薛蟠",
		}},
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "content", data); err != nil {
		t.Fatal(err)
	}
	out := output.String()
	for _, want := range []string{"主持人申诉复核", "punish-uuid-1", "薛蟠", "我认为处罚过重", `/v1/host/appeal/review`} {
		if !strings.Contains(out, want) {
			t.Errorf("appeals page missing %q", want)
		}
	}
}

func TestHostAppealsTemplateRendersEmpty(t *testing.T) {
	tmpl, err := template.ParseFiles("../templates/host.appeals.go.html")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "content", struct {
		SessUser dao.User
		Items    []dao.HostAppealView
	}{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "暂无待复核的申诉") {
		t.Error("empty state message missing")
	}
}

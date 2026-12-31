package route

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	dao "teachat/DAO"
)

// 验证茶议豆荚组件在打码/冻结/黄牌时按展示层规则渲染（不直接透出原文）。
func TestThreadBeanTemplateRendersDisciplineDisplay(t *testing.T) {
	tmpl, err := template.New("component_thread_bean").Funcs(template.FuncMap{
		"subStr": func(value string, n int) string { return value },
	}).ParseFiles(
		"../templates/component_thread_bean.go.html",
		"../templates/component_avatar_name_gender.go.html",
	)
	if err != nil {
		t.Fatal(err)
	}
	data := struct {
		Thread       *dao.Thread
		PostCount    int
		Author       dao.User
		AuthorFamily dao.Family
		AuthorTeam   dao.Team
		IsApproved   bool
		StatsSet     dao.StatsSet
		IsFrozen     bool
		IsMasked     bool
		DisplayBody  string
		PunishBadge  string
	}{
		Thread:      &dao.Thread{Title: "海棠诗", Body: "白如少女的屁股"},
		Author:      dao.User{Id: 1},
		IsFrozen:    true,
		IsMasked:    true,
		DisplayBody: "白？？女？屁？",
		PunishBadge: "yellow",
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "component_thread_bean", data); err != nil {
		t.Fatal(err)
	}
	out := output.String()
	if strings.Contains(out, "白如少女的屁股") {
		t.Fatalf("masked original body leaked into rendered output")
	}
	for _, want := range []string{"白？？女？屁？", "已局部打码", "黄牌", "已冻结"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected rendered output to contain %q", want)
		}
	}
}

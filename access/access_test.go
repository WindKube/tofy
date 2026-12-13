package access

import "testing"

func TestPermissions(t *testing.T) {
	admin := New(1, []string{"platform", "tofy-admins"}, "tofy-admins")
	owner := New(2, []string{"devops"}, "tofy-admins")
	dev := New(3, []string{"backend"}, "tofy-admins")
	nobody := New(4, nil, "tofy-admins")

	if !admin.Admin || owner.Admin || New(5, []string{""}, "").Admin {
		t.Fatal("admin detection")
	}
	if !admin.CanCreateTemplates() || owner.CanCreateTemplates() {
		t.Fatal("template creation is admin only")
	}
	if !owner.CanManageTemplate("devops") || dev.CanManageTemplate("devops") || !admin.CanManageTemplate("devops") {
		t.Fatal("template management")
	}

	restricted := []string{"backend"}
	if !dev.CanRequest("devops", restricted) || nobody.CanRequest("devops", restricted) || !owner.CanRequest("devops", restricted) {
		t.Fatal("restricted request access")
	}
	if !nobody.CanRequest("devops", nil) {
		t.Fatal("open template must be requestable by anyone signed in")
	}

	if !dev.CanActOnRequest(3, "devops") || nobody.CanActOnRequest(3, "devops") || !owner.CanActOnRequest(3, "devops") || !admin.CanActOnRequest(3, "x") {
		t.Fatal("request actions")
	}
	if !admin.CanManageSettings() || owner.CanManageSettings() {
		t.Fatal("settings are admin only")
	}
}

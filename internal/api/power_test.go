package api

import (
	"context"
	"testing"
)

func TestOnlyAdminsSwitchOff(t *testing.T) {
	s, _ := newServer(t, true)
	var asked []string
	s.Power = func(_ context.Context, what string) error { asked = append(asked, what); return nil }
	c := &client{t: t, h: s.Handler()}
	c.want("without login", 401, c.do("POST", "/api/v1/power/reboot", ""))
	if _, err := s.Auth.Create("carla", password, "user", false); err != nil {
		t.Fatal(err)
	}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"carla","password":"`+password+`"}`))
	c.want("no admin", 403, c.do("POST", "/api/v1/power/poweroff", ""))
	if len(asked) != 0 {
		t.Error("only admins may")
	}
	s, _ = newServer(t, false)
	s.Power = func(_ context.Context, what string) error { asked = append(asked, what); return nil }
	c = &client{t: t, h: s.Handler()}
	c.want("another website", 403, c.do("POST", "/api/v1/power/reboot", "", "Sec-Fetch-Site", "cross-site"))
	c.want("something else", 400, c.do("POST", "/api/v1/power/halt", ""))
	c.want("admin", 200, c.do("POST", "/api/v1/power/reboot", ""))
	if len(asked) != 1 || asked[0] != "reboot" {
		t.Error(asked)
	}
	s.Power = nil
	c = &client{t: t, h: s.Handler()}
	c.want("not possible here", 404, c.do("POST", "/api/v1/power/reboot", ""))
}

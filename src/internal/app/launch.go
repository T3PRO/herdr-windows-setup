package app

import (
	"errors"

	"herdrwin/internal/winos"
)

var ErrNoHerdr = errors.New("Herdr is not installed yet. Run HerdrSetup.exe first.")

func (c *Ctx) Launch() ([]string, error) {
	st := c.LoadState()
	var msgs []string
	if res, err := c.Apply(st); err == nil {
		msgs = res.Messages
	} else {
		msgs = append(msgs, err.Error())
	}
	herdr := c.P.HerdrExe()
	if herdr == "" {
		return msgs, ErrNoHerdr
	}
	if wt := winos.FindWT(c.P.Env); wt != "" {
		return msgs, winos.StartDetached(wt, "-w", "new", "new-tab", "-p", ProfileName)
	}
	return msgs, winos.StartDetached("cmd.exe", "/c", "start", "Herdr", herdr)
}

package config

import "fmt"

// Days is a local weekday mask, with Sunday in the least significant bit.
type Planner struct {
	Theme           string `json:"theme"`
	CompareAccounts bool   `json:"compareAccounts"`
	Days            int    `json:"days"`
	Forecast        bool   `json:"forecast"`
	Spike           bool   `json:"spike"`
	Weekly          bool   `json:"weekly"`
}

func (p Planner) valid() bool {
	return p.Days > 0 && p.Days <= 127 && (p.Theme == "pixel" || p.Theme == "minimal" || p.Theme == "lcd" || p.Theme == "compact")
}

func (c *Config) Preferences() Planner {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Planner
}

func (c *Config) SetPlanner(p Planner) error {
	if !p.valid() {
		return fmt.Errorf("invalid theme or work days")
	}
	c.mu.Lock()
	prev := c.Planner
	c.Planner = p
	c.mu.Unlock()
	if err := c.Save(); err != nil {
		c.mu.Lock()
		c.Planner = prev
		c.mu.Unlock()
		return err
	}
	return nil
}

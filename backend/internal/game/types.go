package game

import (
	"time"
)

type Gene struct {
	Schema          int    `json:"schema"`
	Seed            uint64 `json:"seed"`
	AssetVersion    int    `json:"assetVersion"`
	RendererVersion int    `json:"rendererVersion"`
	Egg             int    `json:"egg"`
	Hatched         bool   `json:"hatched"`
	Body            int    `json:"body"`
	Size            int    `json:"size"`
	Palette         int    `json:"palette"`
	Eyes            int    `json:"eyes"`
	EyeCount        int    `json:"eyeCount"`
	Mouth           int    `json:"mouth"`
	Arms            int    `json:"arms"`
	Legs            int    `json:"legs"`
	Ears            int    `json:"ears"`
	Horns           int    `json:"horns"`
	Wings           int    `json:"wings"`
	Tail            int    `json:"tail"`
	Tentacles       int    `json:"tentacles"`
	Pattern         int    `json:"pattern"`
	Organ           int    `json:"organ"`
	Expression      int    `json:"expression"`
	Mutations       uint64 `json:"mutations"`
}
type State struct {
	Gene              Gene               `json:"gene"`
	Params            map[string]float64 `json:"params"`
	Total             uint64             `json:"total"`
	Born              time.Time          `json:"born"`
	LastCare          time.Time          `json:"lastCare"`
	LastMutation      time.Time          `json:"lastMutation"`
	Observation       string             `json:"observation"`
	CareDay           string             `json:"careDay"`
	CareToday         uint64             `json:"careToday"`
	EvolutionProgress float64            `json:"evolutionProgress"`
	Mood              string             `json:"mood"`
	MoodUntil         time.Time          `json:"moodUntil"`
}
type Condition struct {
	Hatched  bool    `json:"hatched,omitempty"`
	MinDays  int     `json:"minDays,omitempty"`
	MinTotal uint64  `json:"minTotal,omitempty"`
	Organ    int     `json:"organ,omitempty"`
	Month    int     `json:"month,omitempty"`
	Param    string  `json:"param,omitempty"`
	MinValue float64 `json:"minValue,omitempty"`
}
type Action struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Description   string             `json:"description"`
	Category      string             `json:"category"`
	Weight        float64            `json:"weight"`
	Condition     Condition          `json:"condition"`
	Effects       map[string]float64 `json:"effects"`
	Icon          string             `json:"icon"`
	Animation     string             `json:"animation"`
	Reaction      string             `json:"reaction"`
	Mood          string             `json:"mood"`
	MutationBoost float64            `json:"mutationBoost"`
}

// PublicAction deliberately excludes categories, effects, weights and conditions.
type PublicAction struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Animation   string `json:"animation"`
}

func (a Action) Public() PublicAction {
	return PublicAction{a.ID, a.Name, a.Description, a.Icon, a.Animation}
}

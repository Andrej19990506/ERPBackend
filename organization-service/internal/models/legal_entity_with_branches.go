package models

// LegalEntityWithBranches представляет ИП с привязанными филиалами
type LegalEntityWithBranches struct {
	LegalEntity
	Branches []Branch `json:"branches"`
}


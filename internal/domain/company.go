package domain

import (
	"time"

	"github.com/google/uuid"
)

type CompanyType string

const (
	TypeCorporations       CompanyType = "Corporations"
	TypeNonProfit          CompanyType = "NonProfit"
	TypeCooperative        CompanyType = "Cooperative"
	TypeSoleProprietorship CompanyType = "Sole Proprietorship"
)

func (t CompanyType) Valid() bool {
	switch t {
	case TypeCorporations, TypeNonProfit, TypeCooperative, TypeSoleProprietorship:
		return true
	default:
		return false
	}
}

type Company struct {
	ID                uuid.UUID   `json:"id"`
	Name              string      `json:"name"`
	Description       *string     `json:"description,omitempty"`
	AmountOfEmployees int         `json:"amount_of_employees"`
	Registered        bool        `json:"registered"`
	Type              CompanyType `json:"type"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

type CreateCompanyInput struct {
	Name              string      `json:"name"`
	Description       *string     `json:"description"`
	AmountOfEmployees *int        `json:"amount_of_employees"`
	Registered        *bool       `json:"registered"`
	Type              CompanyType `json:"type"`
}

type PatchCompanyInput struct {
	Name              *string      `json:"name"`
	Description       *string      `json:"description"`
	AmountOfEmployees *int         `json:"amount_of_employees"`
	Registered        *bool        `json:"registered"`
	Type              *CompanyType `json:"type"`
}

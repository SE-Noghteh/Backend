package models

type EmployerWalletModel struct {
	EmployerID   uint64        `gorm:"primaryKey;autoIncrement:false"`
	Employer     EmployerModel `gorm:"foreignKey:EmployerID;constraint:OnDelete:RESTRICT"`
	BalanceToman int64         `gorm:"not null;default:0;check:employer_wallet_nonnegative,balance_toman >= 0"`
}

func (EmployerWalletModel) TableName() string { return "employer_wallets" }

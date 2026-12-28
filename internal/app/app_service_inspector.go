package app

import (
	"fmt"
	"strings"

	"cs2backup/internal/vcfg"
)

// GetAccountConfigProfile resolves the read-only four-layer effective Config Profile
// (engine defaults < machine convars < user convars & keys < autoexec.cfg / launch +exec / +cvar)
// for the given Steam Account ID. Never modifies any .vcfg or CFG files.
func (s *AppService) GetAccountConfigProfile(accountID string) (*vcfg.ConfigProfile, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("accountID 不能为空")
	}

	steamPath := s.GetSteamPath()
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}

	launchOptions := ""
	if accountID != "game_cfg" {
		if opts, launchErr := s.GetLaunchOptions(accountID); launchErr == nil {
			launchOptions = opts
		}
	}

	profile, err := vcfg.ResolveAccountProfile(steamPath, cfgDir, accountID, launchOptions)
	if err != nil {
		s.LogError(fmt.Sprintf("读取账号配置总览失败 [%s]: %v", accountID, err))
		return nil, err
	}
	return profile, nil
}

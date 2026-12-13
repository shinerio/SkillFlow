package main

import (
	"github.com/shinerio/skillflow/core/platform/vault"
)

func (a *App) ensureVault() *vault.Manager {
	a.vaultMu.Lock()
	defer a.vaultMu.Unlock()
	if a.vault == nil {
		a.vault = vault.NewManager(a.dataDir())
	}
	return a.vault
}

func (a *App) GetVaultStatus() vault.Status {
	return a.ensureVault().Status()
}

func (a *App) InitializeVault(password string) (vault.Status, error) {
	a.logInfof("vault initialize started")
	mgr := a.ensureVault()
	if err := mgr.Initialize(password); err != nil {
		a.logErrorf("vault initialize failed: err=%v", err)
		return mgr.Status(), err
	}
	a.scheduleAutoBackup()
	a.logInfof("vault initialize completed")
	return mgr.Status(), nil
}

func (a *App) UnlockVault(password string) (vault.Status, error) {
	a.logInfof("vault unlock started")
	mgr := a.ensureVault()
	if err := mgr.Unlock(password); err != nil {
		a.logErrorf("vault unlock failed: err=%v", err)
		return mgr.Status(), err
	}
	a.logInfof("vault unlock completed")
	return mgr.Status(), nil
}

func (a *App) LockVault() vault.Status {
	a.logInfof("vault lock started")
	mgr := a.ensureVault()
	mgr.Lock()
	a.logInfof("vault lock completed")
	return mgr.Status()
}

func (a *App) ChangeVaultPassword(oldPassword, newPassword string) (vault.Status, error) {
	a.logInfof("vault password change started")
	mgr := a.ensureVault()
	if err := mgr.ChangePassword(oldPassword, newPassword); err != nil {
		a.logErrorf("vault password change failed: err=%v", err)
		return mgr.Status(), err
	}
	a.scheduleAutoBackup()
	a.logInfof("vault password change completed")
	return mgr.Status(), nil
}

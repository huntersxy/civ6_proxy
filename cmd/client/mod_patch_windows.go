//go:build windows

package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type modPatchReplace struct {
	Old string
	New string
}

type modPatchFileSpec struct {
	RelPath            string
	ExpectedOrigMD5    string
	LegacyPatchedMD5s  []string
	PatchedContent     string
	ExpectedPatchedMD5 string
	Replacements       []modPatchReplace
}

type modPatchSpec struct {
	WorkshopID  string
	Name        string
	Description string
	Files       []modPatchFileSpec
}

type modPatchFileState struct {
	RelPath            string
	Exists             bool
	ActualMD5          string
	ExpectedOrigMD5    string
	PatchedMD5         string
	MatchesOriginal    bool
	MatchesLegacyPatch bool
	MatchesPatched     bool
}

type modPatchStateKind uint8

const (
	modPatchNotFound modPatchStateKind = iota
	modPatchApplied
	modPatchReady
	modPatchMismatch
)

type modPatchStatus struct {
	Spec          modPatchSpec
	WorkshopDir   string
	WorkshopFound bool
	State         modPatchStateKind
	NeedsUpgrade  bool
	HasBackup     bool
	BackupTime    string
	Files         []modPatchFileState
	LastError     string
}

type modPatchBackupManifest struct {
	WorkshopID string            `json:"workshop_id"`
	ModName    string            `json:"mod_name"`
	CreatedAt  string            `json:"created_at"`
	OrigMD5    map[string]string `json:"orig_md5"`
}

func modPatchSpecs() []modPatchSpec {
	return []modPatchSpec{
		{
			WorkshopID:  "3475048047",
			Name:        "自动部署与警戒 (Auto Deploy and Alert)",
			Description: "过滤非本地玩家代发 FORTIFY/ALERT 指令；改用同回合坐标一次性升级跳过标记（避免反相开关卡死与玩家属性不同步），并直接按有序玩家列表执行。",
			Files: []modPatchFileSpec{
				{
					RelPath:         "RUIVO_UI_AUTO_DEPLOYMENT.lua",
					ExpectedOrigMD5: "f53b230b53b48a139af8886a4905f019",
					PatchedContent:  patchedRuivoUIAutoDeploymentLua,
				},
				{
					RelPath:           "RUIVO_GP_AUTO_DEPLOYMENT.lua",
					ExpectedOrigMD5:   "75e4e5f5fabae2f3a5a4eceaee5d9e55",
					LegacyPatchedMD5s: []string{"8ed1cf15ccb5feffde2336149d68c4a3"},
					PatchedContent:    patchedRuivoGPAutoDeploymentLua,
				},
			},
		},
		{
			WorkshopID:  "3536386676",
			Name:        "士气与围城 (Morale and Siege)",
			Description: "单位阵亡加减士气改用真实坐标；围城计数改用格子持久化属性与确定性 OnGameTurnStarted 结算（移除 TurnEnd/LoadGameViewStateDone 非序列化列表），消除联机战时动态修饰器失步。",
			Files: []modPatchFileSpec{
				{
					RelPath:           "APMS_GP.lua",
					ExpectedOrigMD5:   "24687c778a7c1d5a291b8bd7e9dd6e06",
					LegacyPatchedMD5s: []string{"29ee8a9b2c2f99be1d1090ebea54ec3b"},
					PatchedContent:    patchedAPMSGPLua,
				},
			},
		},
		{
			WorkshopID:  "3676624054",
			Name:        "存储生产力 (Store Production)",
			Description: "UI 进度仅由本地玩家经 EXECUTE_SCRIPT 队列提交并按整数去重；利息结算改用确定性 GameEvents.PlayerTurnStarted + 整数百分比 + 回合幂等标记，消除资源数额失步。",
			Files: []modPatchFileSpec{
				{
					RelPath:           "AWASE_MOD_0227_UI.lua",
					ExpectedOrigMD5:   "4ae230ff1143374364c885041990b271",
					LegacyPatchedMD5s: []string{"0f31c3e5b51faf856d5e7d499a3f88ac"},
					PatchedContent:    patchedAwaseUI0227Lua,
				},
				{
					RelPath:           "AWASE_MOD_0227_Gameplay.lua",
					ExpectedOrigMD5:   "36f375178afec06b9ff762be8afb9c35",
					LegacyPatchedMD5s: []string{"40c6ad9395ae991fa3929ec919f6ec53", "ff3927544d54ff2a3f1a8834322351f1"},
					PatchedContent:    patchedAwaseGameplay0227Lua,
				},
			},
		},
		{
			WorkshopID:  "3404475516",
			Name:        "科技/市政扩散模式 (Tech and Civic Spread)",
			Description: "将未序列化的本地内存淘汰表改为 Game:SetProperty 同步属性、按 Index 固定顺序遍历并排序玩家扫描，同时校验取消标记与空指针，防止热重载或多人运算下科技/市政进度分叉。",
			Files: []modPatchFileSpec{
				{
					RelPath:         "TECH_SPREAD_0.lua",
					ExpectedOrigMD5: "a55bb2dcfadc563c484876c44028035d",
					PatchedContent:  patchedTechSpread0Lua,
				},
				{
					RelPath:         "TECH_SPREAD_1.lua",
					ExpectedOrigMD5: "df25374825c068dd853f1dd76bf066ae",
					PatchedContent:  patchedTechSpread1Lua,
				},
				{
					RelPath:         "TECH_SPREAD_2.lua",
					ExpectedOrigMD5: "fac97b26f489dc18dcd3016a25b04e7e",
					PatchedContent:  patchedTechSpread2Lua,
				},
				{
					RelPath:         "CIVIC_SPREAD_0.lua",
					ExpectedOrigMD5: "508b900eca14c45105f1267a37f4824c",
					PatchedContent:  patchedCivicSpread0Lua,
				},
				{
					RelPath:         "CIVIC_SPREAD_1.lua",
					ExpectedOrigMD5: "6a3712f7b10232645b7bbbf2a31753cb",
					PatchedContent:  patchedCivicSpread1Lua,
				},
				{
					RelPath:         "CIVIC_SPREAD_2.lua",
					ExpectedOrigMD5: "1b83da9563d0abd5fff71419e50726d3",
					PatchedContent:  patchedCivicSpread2Lua,
				},
			},
		},
		{
			WorkshopID:  "3594056383",
			Name:        "人类玩家自动修路 (HumanPlayer Build Road)",
			Description: "将表现层事件 Events.UnitMoved 改为确定性 Gameplay 事件 GameEvents.OnUnitMoved，固定道路优先级顺序并补全空指针保护，防止迷雾/快移与重载导致地块修路不同步。",
			Files: []modPatchFileSpec{
				{
					RelPath:         "HumanPlayer_Build_Road.lua",
					ExpectedOrigMD5: "e8877d7869262505a3fe8e481063edd9",
					PatchedContent:  patchedHumanBuildRoadLua,
				},
			},
		},
		{
			WorkshopID:  "3824473635",
			Name:        "智能区域规划器 (Smart District Planner)",
			Description: "打钉/撤销改为批处理广播：挂起 DMT 单钉广播并合并为最后 1 次 Network.BroadcastPlayerInfo，消除一次打钉连发二三十个大包导致全房掉帧。",
			Files: []modPatchFileSpec{
				{
					RelPath:         "Scripts/SDP_Pins.lua",
					ExpectedOrigMD5: "89d843bcd0340faa7f9b90fa083afe32",
					PatchedContent:  patchedSDPPinsLua,
				},
			},
		},
		{
			WorkshopID:  "2428969051",
			Name:        "详细地图钉 (Detailed Map Tacks)",
			Description: "为 DMT_MapPinSubjects 增加反序列化缓存支持规划器批处理广播，并修复放置/在建奇观附近区域钉时 GameInfo.Buildings 索引空值崩溃。",
			Files: []modPatchFileSpec{
				{
					RelPath:         "ui/dmt_mappinsubjectmanager.lua",
					ExpectedOrigMD5: "cdba854523f04080a41554f6db5564d6",
					PatchedContent:  patchedDMTSubjectManagerLua,
				},
				{
					RelPath:            "ui/dmt_yieldcalculator.lua",
					ExpectedOrigMD5:    "a7201980e1ecc1fb32e3bd56a8836556",
					ExpectedPatchedMD5: "7d5d78a0a8b851b8006cffa8a5beacff",
					Replacements:       patchedDMTYieldCalculatorReplacements,
				},
			},
		},
	}
}

func modPatchBackupRoot() string {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if cfgDir, err := os.UserConfigDir(); err == nil {
			base = cfgDir
		}
	}
	return filepath.Join(base, "Civ6Relay", "modpatch_backups")
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func inspectModPatch(spec modPatchSpec, libraryRoots []string, backupRoot string) modPatchStatus {
	st := modPatchStatus{
		Spec:  spec,
		State: modPatchNotFound,
	}
	wsDir, ok := findWorkshopModDir(libraryRoots, civ6SteamAppID, spec.WorkshopID)
	if !ok {
		return st
	}
	st.WorkshopDir = wsDir
	st.WorkshopFound = true

	manifestPath := filepath.Join(backupRoot, spec.WorkshopID, "manifest.json")
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var mf modPatchBackupManifest
		if json.Unmarshal(raw, &mf) == nil && len(mf.OrigMD5) > 0 {
			st.HasBackup = true
			st.BackupTime = mf.CreatedAt
		}
	}

	allExist := true
	allSafeToApply := true
	allPatched := true
	anyLegacy := false
	anyPatched := false
	st.Files = make([]modPatchFileState, 0, len(spec.Files))
	for _, f := range spec.Files {
		patchedMD5 := strings.ToLower(f.ExpectedPatchedMD5)
		if len(f.Replacements) == 0 {
			patchedMD5 = md5Hex([]byte(f.PatchedContent))
		}
		fs := modPatchFileState{
			RelPath:         f.RelPath,
			ExpectedOrigMD5: strings.ToLower(f.ExpectedOrigMD5),
			PatchedMD5:      patchedMD5,
		}
		targetPath := filepath.Join(wsDir, filepath.FromSlash(f.RelPath))
		raw, err := os.ReadFile(targetPath)
		if err != nil {
			allExist = false
			allSafeToApply = false
			allPatched = false
		} else {
			fs.Exists = true
			fs.ActualMD5 = md5Hex(raw)
			fs.MatchesOriginal = strings.EqualFold(fs.ActualMD5, fs.ExpectedOrigMD5)
			fs.MatchesPatched = strings.EqualFold(fs.ActualMD5, fs.PatchedMD5)
			for _, oldMD5 := range f.LegacyPatchedMD5s {
				if strings.EqualFold(fs.ActualMD5, oldMD5) {
					fs.MatchesLegacyPatch = true
					anyLegacy = true
					break
				}
			}
			if fs.MatchesPatched {
				anyPatched = true
			} else {
				allPatched = false
			}
			if !fs.MatchesOriginal && !fs.MatchesPatched && !fs.MatchesLegacyPatch {
				allSafeToApply = false
			}
		}
		st.Files = append(st.Files, fs)
	}

	switch {
	case !allExist:
		st.State = modPatchNotFound
	case allPatched:
		st.State = modPatchApplied
	case allSafeToApply:
		st.State = modPatchReady
		st.NeedsUpgrade = anyLegacy || (st.HasBackup && anyPatched)
	default:
		st.State = modPatchMismatch
	}
	return st
}

func inspectAllModPatches(libraryRoots []string, backupRoot string) []modPatchStatus {
	specs := modPatchSpecs()
	out := make([]modPatchStatus, 0, len(specs))
	for _, spec := range specs {
		out = append(out, inspectModPatch(spec, libraryRoots, backupRoot))
	}
	return out
}

func applyModPatch(spec modPatchSpec, libraryRoots []string, backupRoot string, force bool) (modPatchStatus, error) {
	st := inspectModPatch(spec, libraryRoots, backupRoot)
	if !st.WorkshopFound || st.State == modPatchNotFound {
		return st, fmt.Errorf("未找到工坊 Mod %s 的目标文件", spec.WorkshopID)
	}
	if st.State == modPatchApplied {
		return st, nil
	}
	if !force && st.State != modPatchReady {
		return st, fmt.Errorf("文件 MD5 与预期原版不一致（可点击“强制打补丁”覆盖同 ID Mod）")
	}

	if err := ensureModPatchBackup(st, backupRoot); err != nil {
		return st, fmt.Errorf("备份原文件失败: %w", err)
	}

	for _, f := range spec.Files {
		targetPath := filepath.Join(st.WorkshopDir, filepath.FromSlash(f.RelPath))
		var outBytes []byte
		if len(f.Replacements) > 0 {
			curRaw, err := os.ReadFile(targetPath)
			if err != nil {
				return inspectModPatch(spec, libraryRoots, backupRoot), fmt.Errorf("读取 %s 失败: %w", f.RelPath, err)
			}
			if f.ExpectedPatchedMD5 != "" && strings.EqualFold(md5Hex(curRaw), f.ExpectedPatchedMD5) {
				continue
			}
			replaced, err := applyModPatchReplacements(curRaw, f.Replacements)
			if err != nil {
				return inspectModPatch(spec, libraryRoots, backupRoot), fmt.Errorf("应用 %s 补丁失败: %w", f.RelPath, err)
			}
			if !force && f.ExpectedPatchedMD5 != "" && !strings.EqualFold(md5Hex(replaced), f.ExpectedPatchedMD5) {
				return inspectModPatch(spec, libraryRoots, backupRoot), fmt.Errorf("%s 补丁结果校验不一致", f.RelPath)
			}
			outBytes = replaced
		} else {
			outBytes = []byte(f.PatchedContent)
		}
		if err := os.WriteFile(targetPath, outBytes, 0o644); err != nil {
			return inspectModPatch(spec, libraryRoots, backupRoot), fmt.Errorf("写入 %s 失败（若文明 VI 正在运行请先退出游戏）: %w", f.RelPath, err)
		}
	}
	return inspectModPatch(spec, libraryRoots, backupRoot), nil
}

func applyModPatchReplacements(raw []byte, reps []modPatchReplace) ([]byte, error) {
	text := string(raw)
	for idx, rep := range reps {
		if !strings.Contains(text, rep.Old) {
			return nil, fmt.Errorf("未匹配到替换片段 #%d", idx+1)
		}
		text = strings.Replace(text, rep.Old, rep.New, 1)
	}
	return []byte(text), nil
}

func ensureModPatchBackup(st modPatchStatus, backupRoot string) error {
	dir := filepath.Join(backupRoot, st.Spec.WorkshopID)
	manifestPath := filepath.Join(dir, "manifest.json")
	mf := modPatchBackupManifest{
		WorkshopID: st.Spec.WorkshopID,
		ModName:    st.Spec.Name,
		CreatedAt:  time.Now().Format("2006-01-02 15:04:05"),
		OrigMD5:    make(map[string]string, len(st.Spec.Files)),
	}
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var existing modPatchBackupManifest
		if json.Unmarshal(raw, &existing) == nil && existing.OrigMD5 != nil {
			if existing.CreatedAt != "" {
				mf.CreatedAt = existing.CreatedAt
			}
			for k, v := range existing.OrigMD5 {
				mf.OrigMD5[k] = v
			}
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	needSaveManifest := false
	for _, f := range st.Spec.Files {
		dst := filepath.Join(dir, filepath.FromSlash(f.RelPath))
		if _, hasMD5 := mf.OrigMD5[f.RelPath]; hasMD5 {
			if _, err := os.Stat(dst); err == nil {
				continue
			}
		}
		src := filepath.Join(st.WorkshopDir, filepath.FromSlash(f.RelPath))
		raw, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			return err
		}
		mf.OrigMD5[f.RelPath] = md5Hex(raw)
		needSaveManifest = true
	}
	if !needSaveManifest {
		if _, err := os.Stat(manifestPath); err == nil {
			return nil
		}
	}
	metaBytes, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, metaBytes, 0o644)
}

func restoreModPatch(spec modPatchSpec, libraryRoots []string, backupRoot string) (modPatchStatus, error) {
	st := inspectModPatch(spec, libraryRoots, backupRoot)
	if !st.WorkshopFound {
		return st, fmt.Errorf("未找到工坊 Mod %s 目录", spec.WorkshopID)
	}
	if !st.HasBackup {
		return st, errors.New("未找到原始文件备份，无法自动还原")
	}
	dir := filepath.Join(backupRoot, spec.WorkshopID)
	for _, f := range spec.Files {
		backupPath := filepath.Join(dir, filepath.FromSlash(f.RelPath))
		raw, err := os.ReadFile(backupPath)
		if err != nil {
			return st, fmt.Errorf("读取备份文件 %s 失败: %w", f.RelPath, err)
		}
		targetPath := filepath.Join(st.WorkshopDir, filepath.FromSlash(f.RelPath))
		if err := os.WriteFile(targetPath, raw, 0o644); err != nil {
			return st, fmt.Errorf("还原文件 %s 失败（若文明 VI 正在运行请先退出游戏）: %w", f.RelPath, err)
		}
	}
	_ = os.RemoveAll(dir)
	return inspectModPatch(spec, libraryRoots, backupRoot), nil
}

const patchedRuivoUIAutoDeploymentLua = "--自动驻扎 (Civ6Relay MP Hotfix)\r\n" +
	"function ruivo_AutoGarrison(playerID, unitID, iX, iY)\r\n" +
	"    if playerID ~= Game.GetLocalPlayer() then return end\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer or not pPlayer:IsHuman() then return end\r\n" +
	"    local pUnit = UnitManager.GetUnit(playerID, unitID)\r\n" +
	"    if not pUnit then return end\r\n" +
	"    local thisUnit = GameInfo.Units[pUnit:GetType()]\r\n" +
	"    if not thisUnit or thisUnit.PromotionClass == \"PROMOTION_CLASS_RECON\" then return end\r\n" +
	"    if pUnit:GetProperty(\"ruivoAutoGarrison\") then\r\n" +
	"        UnitManager.RequestOperation(pUnit, UnitOperationTypes.FORTIFY)\r\n" +
	"        UnitManager.RequestOperation(pUnit, UnitOperationTypes.ALERT)\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.UnitTeleported.Add(ruivo_AutoGarrison)\r\n"

const patchedRuivoGPAutoDeploymentLua = "--城市生产单位时，自动分配到城市空的单元格上，如果没有空单元格，则跳过（就正常的在市中心生产）\r\n" +
	"--必须是陆地战斗单位（后期可考虑建造者）\r\n" +
	"--不能在战争状态下触发（蛮族与自由城市除外）\r\n" +
	"--分配后自动驻扎（告诉UI部分）\r\n" +
	"--玩家必须是人类\r\n" +
	"-- Civ6Relay MP Hotfix v2: one-shot same-turn-plot upgrade skip & direct sorted iteration.\r\n" +
	"\r\n" +
	"local PROP_SKIP_UPGRADE = \"ruivoSkipUpgradePlot\"\r\n" +
	"\r\n" +
	"function ruivo_OnUnitAddedToMap(playerID:number, unitID:number, iX:number, iY:number)\r\n" +
	"    local currentTurn = Game.GetCurrentGameTurn()\r\n" +
	"    if not currentTurn or currentTurn < 1 then return end\r\n" +
	"\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer or not pPlayer:IsAlive() or not pPlayer:IsHuman() then return end\r\n" +
	"\r\n" +
	"    -- Consume one-shot upgrade skip marker deterministically so upgraded units are never displaced\r\n" +
	"    local skipKey = pPlayer:GetProperty(PROP_SKIP_UPGRADE)\r\n" +
	"    if skipKey ~= nil then\r\n" +
	"        local expectKey = tostring(currentTurn) .. \":\" .. tostring(iX) .. \":\" .. tostring(iY)\r\n" +
	"        if skipKey == expectKey then\r\n" +
	"            pPlayer:SetProperty(PROP_SKIP_UPGRADE, nil)\r\n" +
	"            return\r\n" +
	"        end\r\n" +
	"        local sep = string.find(tostring(skipKey), \":\", 1, true)\r\n" +
	"        local skipTurn = sep and tonumber(string.sub(tostring(skipKey), 1, sep - 1)) or -1\r\n" +
	"        if skipTurn < currentTurn then\r\n" +
	"            pPlayer:SetProperty(PROP_SKIP_UPGRADE, nil)\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"\r\n" +
	"    --与其他文明处于战争状态则不触发（蛮族和自由城市除外），按固定顺序遍历\r\n" +
	"    local aliveIDs = PlayerManager.GetAliveIDs()\r\n" +
	"    table.sort(aliveIDs)\r\n" +
	"    for _, i in ipairs(aliveIDs) do\r\n" +
	"        local otherPlayer = Players[i]\r\n" +
	"        if i ~= playerID and otherPlayer and otherPlayer:IsAlive() then\r\n" +
	"            local cfg = PlayerConfigurations[i]\r\n" +
	"            local civType = cfg and cfg:GetCivilizationTypeName()\r\n" +
	"            local civLevel = civType and GameInfo.Civilizations[civType] and GameInfo.Civilizations[civType].StartingCivilizationLevelType\r\n" +
	"            if civLevel ~= \"CIVILIZATION_LEVEL_FREE_CITIES\" and civLevel ~= \"CIVILIZATION_LEVEL_TRIBE\" then\r\n" +
	"                if pPlayer:GetDiplomacy():IsAtWarWith(i) then\r\n" +
	"                    return\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"\r\n" +
	"    --必须是自己的单元格\r\n" +
	"    local plot = Map.GetPlot(iX, iY)\r\n" +
	"    if not plot or plot:GetOwner() ~= playerID then return end\r\n" +
	"\r\n" +
	"    --必须是陆地战斗单位\r\n" +
	"    local pUnit = UnitManager.GetUnit(playerID, unitID)\r\n" +
	"    if not pUnit then return end\r\n" +
	"    local thisUnit = GameInfo.Units[pUnit:GetType()]\r\n" +
	"    if not thisUnit or thisUnit.Domain ~= \"DOMAIN_LAND\" then return end\r\n" +
	"    if thisUnit.FormationClass ~= \"FORMATION_CLASS_LAND_COMBAT\" then return end\r\n" +
	"\r\n" +
	"    --开始放置\r\n" +
	"    local pCity = Cities.GetPlotPurchaseCity(plot)\r\n" +
	"    if pCity then\r\n" +
	"        local pCityPlots = pCity:GetOwnedPlots()\r\n" +
	"        for _, pPlot in ipairs(pCityPlots) do\r\n" +
	"            --不是水域、可通行\r\n" +
	"            if pPlot\r\n" +
	"                and not pPlot:IsWater()\r\n" +
	"                and not pPlot:IsImpassable()\r\n" +
	"                then\r\n" +
	"                -- 检查是否已有陆地近战单位或者非自己的单位\r\n" +
	"                local canPlaceUnit = true\r\n" +
	"                local aUnits = Units.GetUnitsInPlot(pPlot)\r\n" +
	"                for _, plotUnit in ipairs(aUnits) do\r\n" +
	"                    if plotUnit:GetOwner() ~= playerID then canPlaceUnit = false break end\r\n" +
	"                    local unitDef = GameInfo.Units[plotUnit:GetType()]\r\n" +
	"                    if unitDef and unitDef.FormationClass == \"FORMATION_CLASS_LAND_COMBAT\" then\r\n" +
	"                        canPlaceUnit = false\r\n" +
	"                        break\r\n" +
	"                    end\r\n" +
	"                end\r\n" +
	"                if canPlaceUnit then\r\n" +
	"                    pUnit:SetProperty(\"ruivoAutoGarrison\", true)\r\n" +
	"                    UnitManager.PlaceUnit(pUnit, pPlot:GetX(), pPlot:GetY())\r\n" +
	"                    UnitManager.RestoreMovementToFormation(pUnit)\r\n" +
	"                    return\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.UnitAddedToMap.Add(ruivo_OnUnitAddedToMap)\r\n" +
	"\r\n" +
	"--广度搜索：以城市中心为起点，一层层往外扫描，收集属于该城市的单元格\r\n" +
	"function ruivoGetCityPlots(pCity, maxRing)\r\n" +
	"    maxRing = tonumber(maxRing)\r\n" +
	"    local CityPlots = {}\r\n" +
	"    local Visited = {}\r\n" +
	"    local Queue = {}\r\n" +
	"\r\n" +
	"    local centerX, centerY = pCity:GetX(), pCity:GetY()\r\n" +
	"    local centerPlot = Map.GetPlot(centerX, centerY)\r\n" +
	"    if not centerPlot then return CityPlots end\r\n" +
	"\r\n" +
	"    Queue[1] = centerPlot\r\n" +
	"    Visited[centerPlot] = true\r\n" +
	"    table.insert(CityPlots, centerPlot)\r\n" +
	"\r\n" +
	"    while #Queue > 0 do\r\n" +
	"        local currentPlot = table.remove(Queue, 1)\r\n" +
	"        local distance = Map.GetPlotDistance(centerX, centerY, currentPlot:GetX(), currentPlot:GetY())\r\n" +
	"        if distance < maxRing then\r\n" +
	"            local adjPlots = Map.GetAdjacentPlots(currentPlot:GetX(), currentPlot:GetY())\r\n" +
	"            for _, adjPlot in ipairs(adjPlots) do\r\n" +
	"                if adjPlot and not Visited[adjPlot] then\r\n" +
	"                    Visited[adjPlot] = true\r\n" +
	"                    table.insert(Queue, adjPlot)\r\n" +
	"                    if Cities.GetPlotPurchaseCity(adjPlot) == pCity then\r\n" +
	"                        table.insert(CityPlots, adjPlot)\r\n" +
	"                    end\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    return CityPlots\r\n" +
	"end\r\n" +
	"\r\n" +
	"--触发警戒/驻扎后关闭自动驻扎标记\r\n" +
	"function OnUnitOperationStarted(playerID, unitID, operationID)\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer or not pPlayer:IsHuman() then return end\r\n" +
	"    local pUnit = UnitManager.GetUnit(playerID, unitID)\r\n" +
	"    if not pUnit then return end\r\n" +
	"    local opInfo = GameInfo.UnitOperations[operationID]\r\n" +
	"    if not opInfo then return end\r\n" +
	"    local opType = opInfo.OperationType\r\n" +
	"    if opType == \"UNITOPERATION_FORTIFY\" or opType == \"UNITOPERATION_ALERT\" then\r\n" +
	"        if pUnit:GetProperty(\"ruivoAutoGarrison\") then\r\n" +
	"            pUnit:SetProperty(\"ruivoAutoGarrison\", false)\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.UnitOperationStarted.Add(OnUnitOperationStarted)\r\n" +
	"\r\n" +
	"local UPGRADE_COMMAND = \"UNITCOMMAND_UPGRADE\"\r\n" +
	"\r\n" +
	"function OnUnitCommandStarted_UpgradeDebug(playerID, unitID, commandType, data1)\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer or not pPlayer:IsHuman() then return end\r\n" +
	"    local unit = UnitManager.GetUnit(playerID, unitID)\r\n" +
	"    if not unit then return end\r\n" +
	"    local cmdInfo = GameInfo.Types[commandType]\r\n" +
	"    if cmdInfo and cmdInfo.Type == UPGRADE_COMMAND then\r\n" +
	"        local turn = Game.GetCurrentGameTurn() or 0\r\n" +
	"        pPlayer:SetProperty(PROP_SKIP_UPGRADE, tostring(turn) .. \":\" .. tostring(unit:GetX()) .. \":\" .. tostring(unit:GetY()))\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.UnitCommandStarted.Add(OnUnitCommandStarted_UpgradeDebug)\r\n"

const patchedAPMSGPLua = "-- Civ6Relay MP Hotfix v2: deterministic plot-property siege state & OnGameTurnStarted tick.\r\n" +
	"local APMS_Lite_Mode = 0\r\n" +
	"local APMS_Switch = 1\r\n" +
	"\r\n" +
	"local Gain_Morale_From_Advantage_Attack = 1\r\n" +
	"local Gain_Morale_From_Unit_Killed = 1\r\n" +
	"local Turn_Multiple_For_Ajust_Morale = 2\r\n" +
	"local Max_Morale = 10\r\n" +
	"\r\n" +
	"local function APMS_SortedAlivePlayers()\r\n" +
	"    local players = Game.GetPlayers{Alive = true} or {}\r\n" +
	"    table.sort(players, function(a, b) return a:GetID() < b:GetID() end)\r\n" +
	"    return players\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function APMS_AnyHumanAtWar()\r\n" +
	"    local players = APMS_SortedAlivePlayers()\r\n" +
	"    for _, p1 in ipairs(players) do\r\n" +
	"        if p1:IsHuman() then\r\n" +
	"            for _, p2 in ipairs(players) do\r\n" +
	"                if p2:GetID() < 62 and p2:GetID() ~= p1:GetID() and p1:GetDiplomacy():IsAtWarWith(p2:GetID()) then\r\n" +
	"                    return true\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    return false\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_Switch_OnDiplomacyDeclareWar(firstPlayerID, secondPlayerID)\r\n" +
	"    if APMS_AnyHumanAtWar() then\r\n" +
	"        APMS_Switch = 1\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_Switch_OnDiplomacyMakePeace(firstPlayerID, secondPlayerID)\r\n" +
	"    if APMS_AnyHumanAtWar() then\r\n" +
	"        APMS_Switch = 1\r\n" +
	"    else\r\n" +
	"        APMS_Switch = 0\r\n" +
	"        for _, player in ipairs(APMS_SortedAlivePlayers()) do\r\n" +
	"            for _, pUnit in player:GetUnits():Members() do\r\n" +
	"                APMS_PropertySet(pUnit:GetOwner(), pUnit:GetID(), 0)\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function Initialize_APMS_Switch()\r\n" +
	"    APMS_Switch = APMS_AnyHumanAtWar() and 1 or 0\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_GP_OnUnitKilledInCombat(killedPlayerID, killedUnitID, playerID, unitID)\r\n" +
	"    if APMS_Switch ~= 1 then return end\r\n" +
	"    local pUnit = UnitManager.GetUnit(playerID, unitID)\r\n" +
	"    if pUnit == nil then return end\r\n" +
	"    local location = pUnit:GetLocation()\r\n" +
	"    if location == nil then return end\r\n" +
	"    local pPlots = Map.GetNeighborPlots(location.x, location.y, 2)\r\n" +
	"    for _, pPlot in ipairs(pPlots) do\r\n" +
	"        local pUnits = Units.GetUnitsInPlot(pPlot)\r\n" +
	"        for _, iUnit in ipairs(pUnits) do\r\n" +
	"            local iPlayerId = iUnit:GetOwner()\r\n" +
	"            if iPlayerId == killedPlayerID then\r\n" +
	"                local rawPro = iUnit:GetProperty('PRO_APMS')\r\n" +
	"                local Former_Pro = tonumber(rawPro) or 0\r\n" +
	"                APMS_PropertySet(iPlayerId, iUnit:GetID(), Former_Pro - Gain_Morale_From_Unit_Killed)\r\n" +
	"            elseif iPlayerId == playerID then\r\n" +
	"                local rawPro = iUnit:GetProperty('PRO_APMS')\r\n" +
	"                local Former_Pro = tonumber(rawPro) or 0\r\n" +
	"                APMS_PropertySet(iPlayerId, iUnit:GetID(), Former_Pro + Gain_Morale_From_Unit_Killed)\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function APMS_TickSiegeProperties()\r\n" +
	"    for _, player in ipairs(APMS_SortedAlivePlayers()) do\r\n" +
	"        local cities = {}\r\n" +
	"        for _, pCity in player:GetCities():Members() do\r\n" +
	"            table.insert(cities, pCity)\r\n" +
	"        end\r\n" +
	"        table.sort(cities, function(a, b) return a:GetID() < b:GetID() end)\r\n" +
	"        for _, pCity in ipairs(cities) do\r\n" +
	"            local cx, cy = pCity:GetX(), pCity:GetY()\r\n" +
	"            local pPlot = Map.GetPlot(cx, cy)\r\n" +
	"            if pPlot ~= nil then\r\n" +
	"                local rawBesieging = pPlot:GetProperty('PRO_APMS_BESIEGING')\r\n" +
	"                local rawCityVal = pPlot:GetProperty('PRO_APMS_CITY')\r\n" +
	"                local formerVal = tonumber(rawCityVal) or 0\r\n" +
	"                if (tonumber(rawBesieging) or 0) == 1 then\r\n" +
	"                    APMS_SIEGE_PropertySet(cx, cy, formerVal + 1)\r\n" +
	"                elseif formerVal > 0 then\r\n" +
	"                    APMS_SIEGE_PropertySet(cx, cy, 0)\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_GP_OnGameTurnStarted(turn)\r\n" +
	"    APMS_TickSiegeProperties()\r\n" +
	"    if APMS_Switch ~= 1 then return end\r\n" +
	"    local currentTurn = Game.GetCurrentGameTurn() or turn or 0\r\n" +
	"    if currentTurn % Turn_Multiple_For_Ajust_Morale == 1 then\r\n" +
	"        for _, player in ipairs(APMS_SortedAlivePlayers()) do\r\n" +
	"            for _, pUnit in player:GetUnits():Members() do\r\n" +
	"                local rawPro = pUnit:GetProperty('PRO_APMS')\r\n" +
	"                local Former_Pro = tonumber(rawPro) or 0\r\n" +
	"                if Former_Pro > 0 then\r\n" +
	"                    APMS_PropertySet(pUnit:GetOwner(), pUnit:GetID(), Former_Pro - 1)\r\n" +
	"                elseif Former_Pro < 0 then\r\n" +
	"                    APMS_PropertySet(pUnit:GetOwner(), pUnit:GetID(), Former_Pro + 1)\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_GP_OnCombat(m_combatResults)\r\n" +
	"    if APMS_Switch ~= 1 or m_combatResults == nil then return end\r\n" +
	"    local attacker = m_combatResults[CombatResultParameters.ATTACKER]\r\n" +
	"    local defender = m_combatResults[CombatResultParameters.DEFENDER]\r\n" +
	"    if attacker == nil or defender == nil then return end\r\n" +
	"    local atkDmg = attacker[CombatResultParameters.DAMAGE_TO]\r\n" +
	"    local defDmg = defender[CombatResultParameters.DAMAGE_TO]\r\n" +
	"    if atkDmg ~= nil and defDmg ~= nil and atkDmg < defDmg and atkDmg ~= 0 then\r\n" +
	"        local info = attacker[CombatResultParameters.ID]\r\n" +
	"        if info ~= nil then\r\n" +
	"            local pUnit = UnitManager.GetUnit(info.player, info.id)\r\n" +
	"            if pUnit ~= nil then\r\n" +
	"                local rawPro = pUnit:GetProperty('PRO_APMS')\r\n" +
	"                local Former_Pro = tonumber(rawPro) or 0\r\n" +
	"                APMS_PropertySet(info.player, info.id, Former_Pro + Gain_Morale_From_Advantage_Attack)\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_GP_OnCitySiegeStatusChanged(playerID, cityID, bIsBesieged)\r\n" +
	"    local pCity = CityManager.GetCity(playerID, cityID)\r\n" +
	"    if pCity == nil then return end\r\n" +
	"    local cx, cy = pCity:GetX(), pCity:GetY()\r\n" +
	"    local pPlot = Map.GetPlot(cx, cy)\r\n" +
	"    if pPlot == nil then return end\r\n" +
	"    if bIsBesieged == true then\r\n" +
	"        pPlot:SetProperty('PRO_APMS_BESIEGING', 1)\r\n" +
	"        local rawCityVal = pPlot:GetProperty('PRO_APMS_CITY')\r\n" +
	"        if (tonumber(rawCityVal) or 0) < 1 then\r\n" +
	"            APMS_SIEGE_PropertySet(cx, cy, 1)\r\n" +
	"        end\r\n" +
	"    else\r\n" +
	"        pPlot:SetProperty('PRO_APMS_BESIEGING', 0)\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_PropertySet(PlayerID, UnitID, Value)\r\n" +
	"    if Value > Max_Morale then\r\n" +
	"        Value = Max_Morale\r\n" +
	"    elseif Value < -Max_Morale then\r\n" +
	"        Value = -Max_Morale\r\n" +
	"    end\r\n" +
	"    local pUnit = UnitManager.GetUnit(PlayerID, UnitID)\r\n" +
	"    if pUnit ~= nil then\r\n" +
	"        pUnit:SetProperty('PRO_APMS', Value)\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function APMS_SIEGE_PropertySet(iX, iY, Value)\r\n" +
	"    local pPlot = Map.GetPlot(iX, iY)\r\n" +
	"    if pPlot == nil then return end\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY', Value)\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY_1', Value % 2)\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY_2', (math.floor(Value / 2)) % 2)\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY_4', (math.floor(Value / 4)) % 2)\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY_8', (math.floor(Value / 8)) % 2)\r\n" +
	"    pPlot:SetProperty('PRO_APMS_CITY_16', (math.floor(Value / 16)) % 2)\r\n" +
	"end\r\n" +
	"\r\n" +
	"function Initialize()\r\n" +
	"    APMS_Lite_Mode = GameInfo.APMS_DATA[\"APMS_Lite_Mode\"].Value or 0\r\n" +
	"    if APMS_Lite_Mode == 1 then\r\n" +
	"        APMS_Switch = 0\r\n" +
	"        Events.DiplomacyDeclareWar.Add(APMS_Switch_OnDiplomacyDeclareWar)\r\n" +
	"        Events.DiplomacyMakePeace.Add(APMS_Switch_OnDiplomacyMakePeace)\r\n" +
	"        Initialize_APMS_Switch()\r\n" +
	"    end\r\n" +
	"\r\n" +
	"    Gain_Morale_From_Advantage_Attack = GameInfo.APMS_DATA[\"Gain_Morale_From_Advantage_Attack\"].Value\r\n" +
	"    Gain_Morale_From_Unit_Killed      = GameInfo.APMS_DATA[\"Gain_Morale_From_Unit_Killed\"].Value\r\n" +
	"    Turn_Multiple_For_Ajust_Morale    = GameInfo.APMS_DATA[\"Turn_Multiple_For_Ajust_Morale\"].Value\r\n" +
	"    Max_Morale                        = GameInfo.APMS_DATA[\"Max_Morale\"].Value\r\n" +
	"\r\n" +
	"    Events.UnitKilledInCombat.Add(APMS_GP_OnUnitKilledInCombat)\r\n" +
	"    GameEvents.OnGameTurnStarted.Add(APMS_GP_OnGameTurnStarted)\r\n" +
	"    Events.Combat.Add(APMS_GP_OnCombat)\r\n" +
	"    Events.CitySiegeStatusChanged.Add(APMS_GP_OnCitySiegeStatusChanged)\r\n" +
	"end\r\n" +
	"\r\n" +
	"Initialize()\r\n"

const patchedAwaseUI0227Lua = "-- AWASE_MOD_0227_UI (Civ6Relay MP Hotfix v2)\r\n" +
	"local PROJECT_HASH = DB.MakeHash(\"PROJECT_AWASE_MOD_0227\")\r\n" +
	"local g_lastSentProgress = {}\r\n" +
	"\r\n" +
	"function OnCityProductionUpdated(playerID, cityID, objectID, productionID)\r\n" +
	"    if playerID ~= Game.GetLocalPlayer() then return end\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if pPlayer == nil or not pPlayer:IsHuman() then return end\r\n" +
	"\r\n" +
	"    local pCity = CityManager.GetCity(playerID, cityID)\r\n" +
	"    if pCity == nil then return end\r\n" +
	"\r\n" +
	"    local pBuildQueue = pCity:GetBuildQueue()\r\n" +
	"    local currentProductionHash = pBuildQueue:GetCurrentProductionTypeHash()\r\n" +
	"    if currentProductionHash == 0 then\r\n" +
	"        currentProductionHash = pBuildQueue:GetPreviousProductionTypeHash()\r\n" +
	"    end\r\n" +
	"\r\n" +
	"    if currentProductionHash == PROJECT_HASH then\r\n" +
	"        local projectInfo = GameInfo.Projects[PROJECT_HASH]\r\n" +
	"        if projectInfo then\r\n" +
	"            local currentProgress = math.floor(pBuildQueue:GetProjectProgress(projectInfo.Index) or 0)\r\n" +
	"            if g_lastSentProgress[cityID] == currentProgress and currentProgress > 0 then\r\n" +
	"                return\r\n" +
	"            end\r\n" +
	"            g_lastSentProgress[cityID] = currentProgress\r\n" +
	"            UI.RequestPlayerOperation(playerID, PlayerOperations.EXECUTE_SCRIPT, {\r\n" +
	"                CityID = cityID,\r\n" +
	"                NewProgress = currentProgress,\r\n" +
	"                OnStart = \"AM0227SyncProjectProgress\"\r\n" +
	"            })\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function OnGameLoadComplete()\r\n" +
	"    g_lastSentProgress = {}\r\n" +
	"    Events.CityProductionUpdated.Add(OnCityProductionUpdated)\r\n" +
	"end\r\n" +
	"\r\n" +
	"Events.LoadGameViewStateDone.Add(OnGameLoadComplete)\r\n"

const patchedAwaseGameplay0227Lua = "-- AWASE_MOD_0227_Gameplay (Civ6Relay MP Hotfix v3)\r\n" +
	"local RESOURCE_NAME = \"RESOURCE_AWASE_MOD_0227_POINTS\"\r\n" +
	"local PROPERTY_KEY = \"AWASE_MOD_0227_LAST_PROGRESS\"\r\n" +
	"local INTEREST_TURN_KEY = \"AWASE_MOD_0227_LAST_INTEREST_TURN\"\r\n" +
	"local POINTS_MAX = 999999\r\n" +
	"\r\n" +
	"ExposedMembers.AWASE_MOD_0227 = ExposedMembers.AWASE_MOD_0227 or {}\r\n" +
	"\r\n" +
	"function SyncProjectProgress(playerID, cityID, newProgress)\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    local pCity = CityManager.GetCity(playerID, cityID)\r\n" +
	"    if not pCity or not pPlayer then return end\r\n" +
	"\r\n" +
	"    local rawNew = newProgress\r\n" +
	"    local rawLast = pCity:GetProperty(PROPERTY_KEY)\r\n" +
	"    local progressInt = math.floor(tonumber(rawNew) or 0)\r\n" +
	"    local lastProgress = math.floor(tonumber(rawLast) or 0)\r\n" +
	"    local amount = progressInt - lastProgress\r\n" +
	"    if amount > 0 then\r\n" +
	"        local resDef = GameInfo.Resources[RESOURCE_NAME]\r\n" +
	"        if not resDef then return end\r\n" +
	"        local resIdx = resDef.Index\r\n" +
	"        local rawCur = pPlayer:GetResources():GetResourceAmount(resIdx)\r\n" +
	"        local currentAmount = math.floor(tonumber(rawCur) or 0)\r\n" +
	"        if currentAmount + amount > POINTS_MAX then\r\n" +
	"            amount = math.max(0, POINTS_MAX - currentAmount)\r\n" +
	"        end\r\n" +
	"        if amount > 0 then\r\n" +
	"            pPlayer:GetResources():ChangeResourceAmount(resIdx, amount)\r\n" +
	"        end\r\n" +
	"        pCity:SetProperty(PROPERTY_KEY, progressInt)\r\n" +
	"    elseif amount < 0 then\r\n" +
	"        pCity:SetProperty(PROPERTY_KEY, progressInt)\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"ExposedMembers.AWASE_MOD_0227.SyncProjectProgress = SyncProjectProgress\r\n" +
	"\r\n" +
	"GameEvents.AM0227SyncProjectProgress.Add(\"AM0227SyncProjectProgress\", function(playerID, args)\r\n" +
	"    if args == nil or args.CityID == nil or args.NewProgress == nil then return end\r\n" +
	"    SyncProjectProgress(playerID, args.CityID, args.NewProgress)\r\n" +
	"end)\r\n" +
	"\r\n" +
	"GameEvents.AM0227ExecutePurchase.Add(\"AM0227ExecutePurchase\", function(playerID, args)\r\n" +
	"    if args == nil or args.CityID == nil or args.Cost == nil then return end\r\n" +
	"    local pCity = CityManager.GetCity(playerID, args.CityID)\r\n" +
	"    if not pCity then return end\r\n" +
	"    local rawCost = args.Cost\r\n" +
	"    local costInt = math.floor(tonumber(rawCost) or 0)\r\n" +
	"    if costInt <= 0 then return end\r\n" +
	"    pCity:GetBuildQueue():AddProgress(costInt)\r\n" +
	"    ReportingEvents.SendLuaEvent(\"AM0227_ProgressAdded\", {\r\n" +
	"        playerID = playerID,\r\n" +
	"        cityID = args.CityID\r\n" +
	"    })\r\n" +
	"end)\r\n" +
	"\r\n" +
	"GameEvents.AM0227DeductPoints.Add(\"AM0227DeductPoints\", function(playerID, args)\r\n" +
	"    if args == nil or args.Amount == nil then return end\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer then return end\r\n" +
	"    local resDef = GameInfo.Resources[RESOURCE_NAME]\r\n" +
	"    if not resDef then return end\r\n" +
	"    local rawAmt = args.Amount\r\n" +
	"    local deductInt = math.floor(tonumber(rawAmt) or 0)\r\n" +
	"    if deductInt <= 0 then return end\r\n" +
	"    pPlayer:GetResources():ChangeResourceAmount(resDef.Index, -deductInt)\r\n" +
	"end)\r\n" +
	"\r\n" +
	"function OnPlayerTurnStarted(playerID)\r\n" +
	"    local pPlayer = Players[playerID]\r\n" +
	"    if not pPlayer or not pPlayer:IsAlive() or not pPlayer:IsHuman() then return end\r\n" +
	"\r\n" +
	"    local currentTurn = Game.GetCurrentGameTurn() or 0\r\n" +
	"    local rawTurn = pPlayer:GetProperty(INTEREST_TURN_KEY)\r\n" +
	"    if (tonumber(rawTurn) or -1) == currentTurn then return end\r\n" +
	"    pPlayer:SetProperty(INTEREST_TURN_KEY, currentTurn)\r\n" +
	"\r\n" +
	"    local playerCulture = pPlayer:GetCulture()\r\n" +
	"    if not playerCulture then return end\r\n" +
	"    local policy = GameInfo.Policies[\"POLICY_AWASE_MOD_0227\"]\r\n" +
	"    if not policy or not playerCulture:IsPolicyActive(policy.Index) then return end\r\n" +
	"\r\n" +
	"    local resDef = GameInfo.Resources[RESOURCE_NAME]\r\n" +
	"    if not resDef then return end\r\n" +
	"    local resIdx = resDef.Index\r\n" +
	"    local rawCur = pPlayer:GetResources():GetResourceAmount(resIdx)\r\n" +
	"    local currentAmount = math.floor(tonumber(rawCur) or 0)\r\n" +
	"    if currentAmount > 0 then\r\n" +
	"        local delta = math.floor(currentAmount / 20)\r\n" +
	"        if currentAmount + delta > POINTS_MAX then\r\n" +
	"            delta = POINTS_MAX - currentAmount\r\n" +
	"        end\r\n" +
	"        if delta > 0 then\r\n" +
	"            pPlayer:GetResources():ChangeResourceAmount(resIdx, delta)\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"GameEvents.PlayerTurnStarted.Add(OnPlayerTurnStarted)\r\n"

const patchedTechSpread0Lua = "-- Tech Spread 0 (Civ6Relay MP Hotfix: sorted tech list + synchronized Game property state)\r\n" +
	"local techList = {}\r\n" +
	"for row in GameInfo.Technologies() do\r\n" +
	"    if row and row.TechnologyType ~= nil and row.Index ~= nil then\r\n" +
	"        table.insert(techList, { Type = row.TechnologyType, Index = row.Index })\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"table.sort(techList, function(a, b) return a.Index < b.Index end)\r\n" +
	"\r\n" +
	"local function AP_TECH_SPREAD_0(turn)\r\n" +
	"    local aliveMajors = {}\r\n" +
	"    for playerID = 0, 31 do\r\n" +
	"        local pPlayer = Players[playerID]\r\n" +
	"        if pPlayer and pPlayer:IsAlive() and pPlayer:IsMajor() then\r\n" +
	"            table.insert(aliveMajors, playerID)\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    local countCiv = #aliveMajors\r\n" +
	"    if countCiv == 0 then return end\r\n" +
	"\r\n" +
	"    for _, entry in ipairs(techList) do\r\n" +
	"        local techIndex = entry.Index\r\n" +
	"        local propKey = \"AP_TECH_SPREAD_DONE_\" .. tostring(techIndex)\r\n" +
	"        if Game:GetProperty(propKey) ~= 1 then\r\n" +
	"            local countWithTech = 0\r\n" +
	"            for _, playerID in ipairs(aliveMajors) do\r\n" +
	"                local techManager = Players[playerID]:GetTechs()\r\n" +
	"                if techManager and techManager:HasTech(techIndex) then\r\n" +
	"                    countWithTech = countWithTech + 1\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"            if countWithTech * 2 > countCiv then\r\n" +
	"                Game:SetProperty(propKey, 1)\r\n" +
	"                for _, playerID in ipairs(aliveMajors) do\r\n" +
	"                    local techManager = Players[playerID]:GetTechs()\r\n" +
	"                    if techManager and not techManager:HasTech(techIndex) then\r\n" +
	"                        techManager:SetResearchProgress(techIndex, techManager:GetResearchCost(techIndex))\r\n" +
	"                    end\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"GameEvents.OnGameTurnStarted.Add(AP_TECH_SPREAD_0)\r\n"

const patchedTechSpread1Lua = "-- Tech Spread 1 (Civ6Relay MP Hotfix: nil/cancel guards & alive-major deterministic loop)\r\n" +
	"local function AP_TECH_SPREAD_1(ePlayer, eTech, isCanceled)\r\n" +
	"    if isCanceled or ePlayer == nil or eTech == nil or eTech < 0 then return end\r\n" +
	"    for playerID = 0, 31 do\r\n" +
	"        if playerID ~= ePlayer then\r\n" +
	"            local player = Players[playerID]\r\n" +
	"            if player and player:IsAlive() and player:IsMajor() then\r\n" +
	"                local techManager = player:GetTechs()\r\n" +
	"                if techManager and not techManager:HasBoostBeenTriggered(eTech) then\r\n" +
	"                    techManager:TriggerBoost(eTech, true)\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.ResearchCompleted.Add(AP_TECH_SPREAD_1)\r\n"

const patchedTechSpread2Lua = "-- Tech Spread 2 (Civ6Relay MP Hotfix: nil/cancel guards & alive-major deterministic loop)\r\n" +
	"local function AP_TECH_SPREAD_2(ePlayer, eTech, isCanceled)\r\n" +
	"    if isCanceled or ePlayer ~= 0 or eTech == nil or eTech < 0 then return end\r\n" +
	"    for playerID = 1, 31 do\r\n" +
	"        local player = Players[playerID]\r\n" +
	"        if player and player:IsAlive() and player:IsMajor() then\r\n" +
	"            local techManager = player:GetTechs()\r\n" +
	"            if techManager and not techManager:HasBoostBeenTriggered(eTech) then\r\n" +
	"                techManager:TriggerBoost(eTech, true)\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.ResearchCompleted.Add(AP_TECH_SPREAD_2)\r\n"

const patchedCivicSpread0Lua = "-- Civic Spread 0 (Civ6Relay MP Hotfix: sorted civic list + synchronized Game property state)\r\n" +
	"local civicList = {}\r\n" +
	"for row in GameInfo.Civics() do\r\n" +
	"    if row and row.CivicType ~= nil and row.Index ~= nil then\r\n" +
	"        table.insert(civicList, { Type = row.CivicType, Index = row.Index })\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"table.sort(civicList, function(a, b) return a.Index < b.Index end)\r\n" +
	"\r\n" +
	"local function AP_CIVIC_SPREAD_0(turn)\r\n" +
	"    local aliveMajors = {}\r\n" +
	"    for playerID = 0, 31 do\r\n" +
	"        local pPlayer = Players[playerID]\r\n" +
	"        if pPlayer and pPlayer:IsAlive() and pPlayer:IsMajor() then\r\n" +
	"            table.insert(aliveMajors, playerID)\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    local countCiv = #aliveMajors\r\n" +
	"    if countCiv == 0 then return end\r\n" +
	"\r\n" +
	"    for _, entry in ipairs(civicList) do\r\n" +
	"        local civicIndex = entry.Index\r\n" +
	"        local propKey = \"AP_CIVIC_SPREAD_DONE_\" .. tostring(civicIndex)\r\n" +
	"        if Game:GetProperty(propKey) ~= 1 then\r\n" +
	"            local countWithCivic = 0\r\n" +
	"            for _, playerID in ipairs(aliveMajors) do\r\n" +
	"                local civicManager = Players[playerID]:GetCulture()\r\n" +
	"                if civicManager and civicManager:HasCivic(civicIndex) then\r\n" +
	"                    countWithCivic = countWithCivic + 1\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"            if countWithCivic * 2 > countCiv then\r\n" +
	"                Game:SetProperty(propKey, 1)\r\n" +
	"                for _, playerID in ipairs(aliveMajors) do\r\n" +
	"                    local civicManager = Players[playerID]:GetCulture()\r\n" +
	"                    if civicManager and not civicManager:HasCivic(civicIndex) then\r\n" +
	"                        civicManager:SetCulturalProgress(civicIndex, civicManager:GetCultureCost(civicIndex))\r\n" +
	"                    end\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"GameEvents.OnGameTurnStarted.Add(AP_CIVIC_SPREAD_0)\r\n"

const patchedCivicSpread1Lua = "-- Civic Spread 1 (Civ6Relay MP Hotfix: nil/cancel guards & alive-major deterministic loop)\r\n" +
	"local function AP_CIVIC_SPREAD_1(ePlayer, eCivic, isCanceled)\r\n" +
	"    if isCanceled or ePlayer == nil or eCivic == nil or eCivic < 0 then return end\r\n" +
	"    for playerID = 0, 31 do\r\n" +
	"        if playerID ~= ePlayer then\r\n" +
	"            local player = Players[playerID]\r\n" +
	"            if player and player:IsAlive() and player:IsMajor() then\r\n" +
	"                local civicManager = player:GetCulture()\r\n" +
	"                if civicManager and not civicManager:HasBoostBeenTriggered(eCivic) then\r\n" +
	"                    civicManager:TriggerBoost(eCivic, true)\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.CivicCompleted.Add(AP_CIVIC_SPREAD_1)\r\n"

const patchedCivicSpread2Lua = "-- Civic Spread 2 (Civ6Relay MP Hotfix: nil/cancel guards & alive-major deterministic loop)\r\n" +
	"local function AP_CIVIC_SPREAD_2(ePlayer, eCivic, isCanceled)\r\n" +
	"    if isCanceled or ePlayer ~= 0 or eCivic == nil or eCivic < 0 then return end\r\n" +
	"    for playerID = 1, 31 do\r\n" +
	"        local player = Players[playerID]\r\n" +
	"        if player and player:IsAlive() and player:IsMajor() then\r\n" +
	"            local civicManager = player:GetCulture()\r\n" +
	"            if civicManager and not civicManager:HasBoostBeenTriggered(eCivic) then\r\n" +
	"                civicManager:TriggerBoost(eCivic, true)\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"Events.CivicCompleted.Add(AP_CIVIC_SPREAD_2)\r\n"

const patchedHumanBuildRoadLua = "-- Auto Build Route (Civ6Relay MP Hotfix: GameEvents.OnUnitMoved + deterministic ordering + nil-guards)\r\n" +
	"function GetPlayerRouteType(player)\r\n" +
	"    if not player then return nil end\r\n" +
	"    local playerEra = GameInfo.Eras[player:GetEra()]\r\n" +
	"    if not playerEra then return nil end\r\n" +
	"    local playerTech = player:GetTechs()\r\n" +
	"\r\n" +
	"    local playerRoute = nil\r\n" +
	"    for routeType in GameInfo.Routes() do\r\n" +
	"        local prereqEra = routeType.PrereqEra and GameInfo.Eras[routeType.PrereqEra] or nil\r\n" +
	"        local eraChronology = prereqEra and prereqEra.ChronologyIndex or -1\r\n" +
	"        local canBuild = (eraChronology <= playerEra.ChronologyIndex)\r\n" +
	"        if canBuild and GameInfo.Routes_XP2 then\r\n" +
	"            local era_XP2 = GameInfo.Routes_XP2[routeType.RouteType]\r\n" +
	"            if era_XP2 and era_XP2.PrereqTech then\r\n" +
	"                local requiredTech = GameInfo.Technologies[era_XP2.PrereqTech]\r\n" +
	"                if requiredTech and (not playerTech or not playerTech:HasTech(requiredTech.Index)) then\r\n" +
	"                    canBuild = false\r\n" +
	"                end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"        if canBuild then\r\n" +
	"            if not playerRoute\r\n" +
	"                or routeType.PlacementValue > playerRoute.PlacementValue\r\n" +
	"                or (routeType.PlacementValue == playerRoute.PlacementValue and routeType.Index > playerRoute.Index) then\r\n" +
	"                playerRoute = routeType\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    return playerRoute\r\n" +
	"end\r\n" +
	"\r\n" +
	"function OnUnitMoved(playerId:number, unitId:number)\r\n" +
	"    local player = Players[playerId]\r\n" +
	"    if not player or not player:IsAlive() or not player:IsHuman() then return end\r\n" +
	"\r\n" +
	"    local unit = UnitManager.GetUnit(playerId, unitId)\r\n" +
	"    if not unit then return end\r\n" +
	"    local unitType = GameInfo.Units[unit:GetType()]\r\n" +
	"    if not unitType or unitType.Domain ~= \"DOMAIN_LAND\" then return end\r\n" +
	"\r\n" +
	"    local ux, uy = unit:GetX(), unit:GetY()\r\n" +
	"    if ux == nil or uy == nil or ux < 0 or uy < 0 then return end\r\n" +
	"    local plot = Map.GetPlot(ux, uy)\r\n" +
	"    if not plot or plot:IsWater() then return end\r\n" +
	"\r\n" +
	"    local buildingRouteType = GetPlayerRouteType(player)\r\n" +
	"    if not buildingRouteType then return end\r\n" +
	"    local currentRouteType = plot:GetRouteType()\r\n" +
	"    local currentRoute = (currentRouteType ~= nil and currentRouteType ~= -1) and GameInfo.Routes[currentRouteType] or nil\r\n" +
	"    if not currentRoute or buildingRouteType.PlacementValue > currentRoute.PlacementValue then\r\n" +
	"        RouteBuilder.SetRouteType(plot, buildingRouteType.Index)\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"GameEvents.OnUnitMoved.Add(OnUnitMoved)\r\n"

const patchedSDPPinsLua = "-- SDP_Pins (Civ6Relay MP Perf Hotfix: coalesce DMT yields & broadcast once per Place/Undo batch)\r\n" +
	"SDP_Pins = {}\r\n" +
	"\r\n" +
	"SDP_Pins.CONFIG_KEY = \"SDP_PinBatches\"\r\n" +
	"\r\n" +
	"local m_batches = {}\r\n" +
	"\r\n" +
	"local function PinAt(cfg, x, y)\r\n" +
	"  for _, pin in pairs(cfg:GetMapPins()) do\r\n" +
	"    if pin:GetHexX() == x and pin:GetHexY() == y then return pin end\r\n" +
	"  end\r\n" +
	"  return nil\r\n" +
	"end\r\n" +
	"\r\n" +
	"SDP_Pins.REMIND_ICON = \"ICON_UNITOPERATION_REMOVE_FEATURE\"\r\n" +
	"\r\n" +
	"function SDP_Pins.SafeName(name)\r\n" +
	"  return (tostring(name or \"\"):gsub(\"[,;|]\", \" \"))\r\n" +
	"end\r\n" +
	"local function EncodePin(p)\r\n" +
	"  return table.concat({ p.ID or 0, p.X, p.Y, p.Icon or \"\", p.Name or \"\" }, \":\")\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function DecodePin(text)\r\n" +
	"  local id, x, y, icon, name = text:match(\"^(%-?%d+):(%-?%d+):(%-?%d+):([^:]*):(.*)$\")\r\n" +
	"  if id == nil then return nil end\r\n" +
	"  return { ID = tonumber(id), X = tonumber(x), Y = tonumber(y), Icon = icon, Name = name }\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function EncodeList(list)\r\n" +
	"  local parts = {}\r\n" +
	"  for _, p in ipairs(list) do parts[#parts + 1] = EncodePin(p) end\r\n" +
	"  return table.concat(parts, \",\")\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function DecodeList(text)\r\n" +
	"  local list = {}\r\n" +
	"  for part in (text or \"\"):gmatch(\"[^,]+\") do\r\n" +
	"    local p = DecodePin(part)\r\n" +
	"    if p ~= nil then list[#list + 1] = p end\r\n" +
	"  end\r\n" +
	"  return list\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function Save(playerID)\r\n" +
	"  local parts = {}\r\n" +
	"  for _, batch in ipairs(m_batches[playerID] or {}) do\r\n" +
	"    local text = EncodeList(batch.Pins)\r\n" +
	"    if batch.Replaced and #batch.Replaced > 0 then text = text .. \"|\" .. EncodeList(batch.Replaced) end\r\n" +
	"    parts[#parts + 1] = text\r\n" +
	"  end\r\n" +
	"  PlayerConfigurations[playerID]:SetValue(SDP_Pins.CONFIG_KEY, table.concat(parts, \";\"))\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function Unchanged(cfg, record)\r\n" +
	"  local pin = cfg:GetMapPinID(record.ID)\r\n" +
	"  return pin ~= nil and pin:GetHexX() == record.X and pin:GetHexY() == record.Y\r\n" +
	"    and (pin:GetIconName() or \"\") == record.Icon and (pin:GetName() or \"\") == record.Name\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function Batches(playerID)\r\n" +
	"  local batches = m_batches[playerID]\r\n" +
	"  if batches ~= nil then return batches end\r\n" +
	"  batches = {}\r\n" +
	"  local cfg = PlayerConfigurations[playerID]\r\n" +
	"  local text = cfg:GetValue(SDP_Pins.CONFIG_KEY)\r\n" +
	"  for chunk in (type(text) == \"string\" and text or \"\"):gmatch(\"[^;]+\") do\r\n" +
	"    local pinsText, replacedText = chunk:match(\"^([^|]*)|?(.*)$\")\r\n" +
	"    local pins = {}\r\n" +
	"    for _, record in ipairs(DecodeList(pinsText)) do\r\n" +
	"      if Unchanged(cfg, record) then pins[#pins + 1] = record end\r\n" +
	"    end\r\n" +
	"    local replaced = DecodeList(replacedText)\r\n" +
	"    if #pins > 0 or #replaced > 0 then batches[#batches + 1] = { Pins = pins, Replaced = replaced } end\r\n" +
	"  end\r\n" +
	"  m_batches[playerID] = batches\r\n" +
	"  return batches\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SDP_Pins.Reset()\r\n" +
	"  m_batches = {}\r\n" +
	"end\r\n" +
	"\r\n" +
	"SDP_Pins.CENTER_ICON = \"ICON_DISTRICT_CITY_CENTER\"\r\n" +
	"\r\n" +
	"function SDP_Pins.Own(playerID, numbers)\r\n" +
	"  local wanted = {}\r\n" +
	"  for _, n in ipairs(numbers or {}) do wanted[tostring(n)] = true end\r\n" +
	"  local cfg, out = PlayerConfigurations[playerID], {}\r\n" +
	"  for _, batch in ipairs(Batches(playerID)) do\r\n" +
	"    for _, record in ipairs(batch.Pins) do\r\n" +
	"      local number = record.Name:match(\"^(%d+)\") or \"\"\r\n" +
	"      if wanted[number] and record.Icon ~= SDP_Pins.CENTER_ICON and Unchanged(cfg, record) then out[#out + 1] = record end\r\n" +
	"    end\r\n" +
	"  end\r\n" +
	"  table.sort(out, function(a, b) return Map.GetPlotIndex(a.X, a.Y) < Map.GetPlotIndex(b.X, b.Y) end)\r\n" +
	"  return out\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function Delete(cfg, id)\r\n" +
	"  LuaEvents.DMT_MapPinRemoved(cfg:GetMapPinID(id))\r\n" +
	"  cfg:DeleteMapPin(id)\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function Make(cfg, entries)\r\n" +
	"  local made = {}\r\n" +
	"  for _, entry in ipairs(entries) do\r\n" +
	"    if PinAt(cfg, entry.X, entry.Y) == nil then\r\n" +
	"      local pin = cfg:GetMapPin(entry.X, entry.Y)\r\n" +
	"      local icon = entry.Icon or (\"ICON_\" .. entry.Type)\r\n" +
	"      local name = SDP_Pins.SafeName(entry.Name)\r\n" +
	"      pin:SetName(name)\r\n" +
	"      pin:SetIconName(icon)\r\n" +
	"      made[#made + 1] = { ID = pin:GetID(), X = entry.X, Y = entry.Y, Icon = icon, Name = name }\r\n" +
	"    end\r\n" +
	"  end\r\n" +
	"  return made\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function AnnounceDMT(cfg, records)\r\n" +
	"  for _, record in ipairs(records) do\r\n" +
	"    LuaEvents.DMT_MapPinAdded(cfg:GetMapPinID(record.ID))\r\n" +
	"  end\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SDP_Pins.Place(playerID, plan, options)\r\n" +
	"  local cfg = PlayerConfigurations[playerID]\r\n" +
	"  local batches = Batches(playerID)\r\n" +
	"  local replaced = {}\r\n" +
	"  local made = {}\r\n" +
	"  LuaEvents.DMT_SetBatchBroadcast(true)\r\n" +
	"  local ok, err = pcall(function()\r\n" +
	"    for _, record in ipairs((options and options.Replace) or {}) do\r\n" +
	"      if Unchanged(cfg, record) then\r\n" +
	"        Delete(cfg, record.ID)\r\n" +
	"        replaced[#replaced + 1] = { ID = 0, X = record.X, Y = record.Y, Icon = record.Icon, Name = record.Name }\r\n" +
	"      end\r\n" +
	"    end\r\n" +
	"    if #replaced > 0 then\r\n" +
	"      for _, batch in ipairs(batches) do\r\n" +
	"        local keep = {}\r\n" +
	"        for _, record in ipairs(batch.Pins) do\r\n" +
	"          if cfg:GetMapPinID(record.ID) ~= nil then keep[#keep + 1] = record end\r\n" +
	"        end\r\n" +
	"        batch.Pins = keep\r\n" +
	"      end\r\n" +
	"    end\r\n" +
	"    made = Make(cfg, plan)\r\n" +
	"    if #made == 0 and #replaced == 0 then return end\r\n" +
	"    AnnounceDMT(cfg, made)\r\n" +
	"    if #made > 0 then UI.PlaySound(\"Map_Pin_Add\") end\r\n" +
	"    batches[#batches + 1] = { Pins = made, Replaced = replaced }\r\n" +
	"    Save(playerID)\r\n" +
	"  end)\r\n" +
	"  LuaEvents.DMT_SetBatchBroadcast(false, true)\r\n" +
	"  if not ok then error(err, 0) end\r\n" +
	"  if #made == 0 and #replaced == 0 then return 0 end\r\n" +
	"  Network.BroadcastPlayerInfo()\r\n" +
	"  return #made\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SDP_Pins.CanUndo(playerID)\r\n" +
	"  return #Batches(playerID or Game.GetLocalPlayer()) > 0\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SDP_Pins.LastBatch(playerID)\r\n" +
	"  local batches = Batches(playerID or Game.GetLocalPlayer())\r\n" +
	"  return batches[#batches]\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SDP_Pins.UndoLast(playerID)\r\n" +
	"  playerID = playerID or Game.GetLocalPlayer()\r\n" +
	"  local batches = Batches(playerID)\r\n" +
	"  local batch = table.remove(batches)\r\n" +
	"  if batch == nil then return 0 end\r\n" +
	"  local cfg = PlayerConfigurations[playerID]\r\n" +
	"  local removed = 0\r\n" +
	"  LuaEvents.DMT_SetBatchBroadcast(true)\r\n" +
	"  local ok, err = pcall(function()\r\n" +
	"    for i = #batch.Pins, 1, -1 do\r\n" +
	"      local record = batch.Pins[i]\r\n" +
	"      if Unchanged(cfg, record) then\r\n" +
	"        Delete(cfg, record.ID)\r\n" +
	"        removed = removed + 1\r\n" +
	"      end\r\n" +
	"    end\r\n" +
	"    if batch.Replaced and #batch.Replaced > 0 then\r\n" +
	"      local restored = Make(cfg, batch.Replaced)\r\n" +
	"      AnnounceDMT(cfg, restored)\r\n" +
	"      if #restored > 0 then batches[#batches + 1] = { Pins = restored, Replaced = {} } end\r\n" +
	"    end\r\n" +
	"    Save(playerID)\r\n" +
	"  end)\r\n" +
	"  LuaEvents.DMT_SetBatchBroadcast(false, true)\r\n" +
	"  if not ok then error(err, 0) end\r\n" +
	"  Network.BroadcastPlayerInfo()\r\n" +
	"  UI.PlaySound(\"Map_Pin_Remove\")\r\n" +
	"  return removed\r\n" +
	"end\r\n"

const patchedDMTSubjectManagerLua = "-- Civ6Relay MP Perf Hotfix: raw-string memoized deserialize cache & batch broadcast defer.\r\n" +
	"include(\"dmt_serialize\");\r\n" +
	"\r\n" +
	"local MAIN_CACHE_KEY:string = \"DMT_MapPinSubjects\";\r\n" +
	"\r\n" +
	"local bUnbroadcastedChanges:boolean = false;\r\n" +
	"local m_batchBroadcastDepth:number = 0;\r\n" +
	"local m_tableCache = {};\r\n" +
	"\r\n" +
	"local function CloneValue(v)\r\n" +
	"    if type(v) ~= \"table\" then return v; end\r\n" +
	"    local copy = {};\r\n" +
	"    for k, val in pairs(v) do\r\n" +
	"        copy[k] = CloneValue(val);\r\n" +
	"    end\r\n" +
	"    return copy;\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function GetCachedTableReadOnly(playerID:number, key:string)\r\n" +
	"    local playerConfig = PlayerConfigurations[playerID];\r\n" +
	"    if not playerConfig then\r\n" +
	"        return nil;\r\n" +
	"    end\r\n" +
	"    local serializedTable = playerConfig:GetValue(key);\r\n" +
	"    if not serializedTable then\r\n" +
	"        return nil;\r\n" +
	"    end\r\n" +
	"    local byKey = m_tableCache[key];\r\n" +
	"    if byKey == nil then\r\n" +
	"        byKey = {};\r\n" +
	"        m_tableCache[key] = byKey;\r\n" +
	"    end\r\n" +
	"    local entry = byKey[playerID];\r\n" +
	"    if entry ~= nil and entry.raw == serializedTable then\r\n" +
	"        return entry.tbl;\r\n" +
	"    end\r\n" +
	"    local deserializedTable = deserialize(serializedTable);\r\n" +
	"    byKey[playerID] = { raw = serializedTable, tbl = deserializedTable };\r\n" +
	"    return deserializedTable;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function ClearMapPinSubject(playerID:number, posX:number, posY:number)\r\n" +
	"    UpdateMapPinSubject(playerID, posX, posY, nil);\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetMapPinSubject(playerID:number, posX:number, posY:number)\r\n" +
	"    local mapPinSubjectTable = GetCachedTableReadOnly(playerID, MAIN_CACHE_KEY);\r\n" +
	"    if not mapPinSubjectTable then return nil; end\r\n" +
	"    return mapPinSubjectTable[GetMapPinSubjectCacheKey(posX, posY)];\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetAdjacentMapPinSubjects(playerID:number, posX:number, posY:number)\r\n" +
	"    local mapPinSubjectTable = GetCachedTableReadOnly(playerID, MAIN_CACHE_KEY) or {};\r\n" +
	"    local adjPins = {};\r\n" +
	"    local adjPlots = Map.GetAdjacentPlots(posX, posY);\r\n" +
	"    for i, plot in pairs(adjPlots) do\r\n" +
	"        if plot ~= nil then\r\n" +
	"            local pinSubject = mapPinSubjectTable[GetMapPinSubjectCacheKey(plot:GetX(), plot:GetY())];\r\n" +
	"            if pinSubject then\r\n" +
	"                table.insert(adjPins, CloneValue(pinSubject));\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    return adjPins;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetSelfAndAdjacentMapPinSubjects(playerID:number, posX:number, posY:number)\r\n" +
	"    local pins = {};\r\n" +
	"    local currentPin = GetMapPinSubject(playerID, posX, posY);\r\n" +
	"    if currentPin == nil then\r\n" +
	"        return GetAdjacentMapPinSubjects(playerID, posX, posY);\r\n" +
	"    end\r\n" +
	"    table.insert(pins, CloneValue(currentPin));\r\n" +
	"    local adjPins = GetAdjacentMapPinSubjects(playerID, posX, posY);\r\n" +
	"    for _, adjPin in ipairs(adjPins) do\r\n" +
	"        table.insert(pins, adjPin);\r\n" +
	"    end\r\n" +
	"    return pins;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetAllMapPinSubjectsOnPlots(playerID:number, plots:table)\r\n" +
	"    local mapPinSubjectTable = GetCachedTableReadOnly(playerID, MAIN_CACHE_KEY) or {};\r\n" +
	"    local allPins = {};\r\n" +
	"    for i, plot in pairs(plots) do\r\n" +
	"        if plot ~= nil then\r\n" +
	"            local pinSubject = mapPinSubjectTable[GetMapPinSubjectCacheKey(plot:GetX(), plot:GetY())];\r\n" +
	"            if pinSubject then\r\n" +
	"                table.insert(allPins, CloneValue(pinSubject));\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"    return allPins;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetAllMapPinSubjects(playerID:number)\r\n" +
	"    local allPins = {};\r\n" +
	"    local mapPinSubjectTable = GetCachedTableReadOnly(playerID, MAIN_CACHE_KEY) or {};\r\n" +
	"    for key, pinSubject in pairs(mapPinSubjectTable) do\r\n" +
	"        table.insert(allPins, CloneValue(pinSubject));\r\n" +
	"    end\r\n" +
	"    return allPins;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function UpdateMapPinSubject(playerID:number, posX:number, posY:number, pinSubject:table)\r\n" +
	"    local mapPinSubjectTable = LoadMapPinSubjectTable(playerID, MAIN_CACHE_KEY) or {};\r\n" +
	"    local savedPinSubject = mapPinSubjectTable[GetMapPinSubjectCacheKey(posX, posY)];\r\n" +
	"    if DeepCompare(savedPinSubject, pinSubject) then\r\n" +
	"        return;\r\n" +
	"    end\r\n" +
	"    mapPinSubjectTable[GetMapPinSubjectCacheKey(posX, posY)] = pinSubject;\r\n" +
	"    SaveMapPinSubjectTable(playerID, MAIN_CACHE_KEY, mapPinSubjectTable);\r\n" +
	"end\r\n" +
	"\r\n" +
	"function GetMapPinSubjectCacheKey(posX:number, posY:number)\r\n" +
	"    return posX .. \"_\" .. posY;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function LoadMapPinSubjectTable(playerID:number, key:string)\r\n" +
	"    local cached = GetCachedTableReadOnly(playerID, key);\r\n" +
	"    if cached == nil then\r\n" +
	"        return nil;\r\n" +
	"    end\r\n" +
	"    return CloneValue(cached);\r\n" +
	"end\r\n" +
	"\r\n" +
	"function SaveMapPinSubjectTable(playerID:number, key:string, value:table)\r\n" +
	"    local playerConfig = PlayerConfigurations[playerID];\r\n" +
	"    if not playerConfig then\r\n" +
	"        return;\r\n" +
	"    end\r\n" +
	"    local serializedTable = serialize(value);\r\n" +
	"    playerConfig:SetValue(key, serializedTable);\r\n" +
	"    local byKey = m_tableCache[key];\r\n" +
	"    if byKey == nil then\r\n" +
	"        byKey = {};\r\n" +
	"        m_tableCache[key] = byKey;\r\n" +
	"    end\r\n" +
	"    byKey[playerID] = { raw = serializedTable, tbl = CloneValue(value) };\r\n" +
	"    bUnbroadcastedChanges = true;\r\n" +
	"end\r\n" +
	"\r\n" +
	"function BroadcastMapPinSubjects()\r\n" +
	"    if not bUnbroadcastedChanges or m_batchBroadcastDepth > 0 then\r\n" +
	"        return;\r\n" +
	"    end\r\n" +
	"    Network.BroadcastPlayerInfo();\r\n" +
	"    bUnbroadcastedChanges = false;\r\n" +
	"end\r\n" +
	"\r\n" +
	"local function OnDMTSetBatchBroadcast(active:boolean, suppressFlush:boolean)\r\n" +
	"    if active then\r\n" +
	"        m_batchBroadcastDepth = m_batchBroadcastDepth + 1;\r\n" +
	"    else\r\n" +
	"        if m_batchBroadcastDepth > 0 then\r\n" +
	"            m_batchBroadcastDepth = m_batchBroadcastDepth - 1;\r\n" +
	"        end\r\n" +
	"        if m_batchBroadcastDepth == 0 then\r\n" +
	"            if suppressFlush then\r\n" +
	"                bUnbroadcastedChanges = false;\r\n" +
	"            else\r\n" +
	"                BroadcastMapPinSubjects();\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"    end\r\n" +
	"end\r\n" +
	"if LuaEvents and LuaEvents.DMT_SetBatchBroadcast then\r\n" +
	"    LuaEvents.DMT_SetBatchBroadcast.Remove(OnDMTSetBatchBroadcast);\r\n" +
	"    LuaEvents.DMT_SetBatchBroadcast.Add(OnDMTSetBatchBroadcast);\r\n" +
	"end\r\n" +
	"\r\n" +
	"function DeepCompare( table1, table2 )\r\n" +
	"    local avoid_loops = {}\r\n" +
	"\r\n" +
	"    local function recurse(t1, t2)\r\n" +
	"        if type(t1) ~= type(t2) then return false; end\r\n" +
	"        if type(t1) ~= \"table\" then return (t1 == t2); end\r\n" +
	"        if avoid_loops[t1] then return avoid_loops[t1] == t2; end\r\n" +
	"        avoid_loops[t1] = t2;\r\n" +
	"        local t2keys = {}\r\n" +
	"        local t2tablekeys = {}\r\n" +
	"        for k, _ in pairs(t2) do\r\n" +
	"            if type(k) == \"table\" then table.insert(t2tablekeys, k); end\r\n" +
	"            t2keys[k] = true;\r\n" +
	"        end\r\n" +
	"        for k1, v1 in pairs(t1) do\r\n" +
	"            local v2 = t2[k1]\r\n" +
	"            if type(k1) == \"table\" then\r\n" +
	"                local ok = false\r\n" +
	"                for i, tk in ipairs(t2tablekeys) do\r\n" +
	"                    if DeepCompare(k1, tk) and recurse(v1, t2[tk]) then\r\n" +
	"                        table.remove(t2tablekeys, i)\r\n" +
	"                        t2keys[tk] = nil\r\n" +
	"                        ok = true\r\n" +
	"                        break;\r\n" +
	"                    end\r\n" +
	"                end\r\n" +
	"                if not ok then return false; end\r\n" +
	"            else\r\n" +
	"                if v2 == nil then return false; end\r\n" +
	"                t2keys[k1] = nil\r\n" +
	"                if not recurse(v1, v2) then return false; end\r\n" +
	"            end\r\n" +
	"        end\r\n" +
	"        if next(t2keys) then return false; end\r\n" +
	"        return true;\r\n" +
	"    end\r\n" +
	"\r\n" +
	"    return recurse(table1, table2);\r\n" +
	"end\r\n"

var patchedDMTYieldCalculatorReplacements = []modPatchReplace{
	{
		Old: "    -- Already has wonder?\r\n" +
			"    if features[AdjacencyBonusTypes.ADJACENCY_WONDER] ~= nil then\r\n" +
			"        -- Check if the plot has a wonder.\r\n" +
			"        canPlace = false;\r\n" +
			"        table.insert(reasons, GetCannotPlaceReasonString(GameInfo.Buildings[features[AdjacencyBonusTypes.ADJACENCY_WONDER]].Name));\r\n" +
			"    end\r\n" +
			"    -- Already has district?\r\n" +
			"    if features[AdjacencyBonusTypes.ADJACENCY_DISTRICT] and features[AdjacencyBonusTypes.ADJACENCY_DISTRICT] ~= pinSubject.Key then\r\n" +
			"        -- Check if the plot has a district that is different from the pin.\r\n" +
			"        canPlace = false;\r\n" +
			"        table.insert(reasons, GetCannotPlaceReasonString(GameInfo.Districts[features[AdjacencyBonusTypes.ADJACENCY_DISTRICT]].Name));\r\n" +
			"    end\r\n" +
			"    -- Cannot harvest resource?\r\n" +
			"    if not CanHarvestResource(features[AdjacencyBonusTypes.ADJACENCY_RESOURCE]) and not IsCityCenter(pinSubject.Key) then\r\n" +
			"        -- Check if the plot has a resource that cannot be harvested. City center can be placed on not harvestable resources.\r\n" +
			"        canPlace = false;\r\n" +
			"        table.insert(reasons, GetCannotPlaceReasonString(GameInfo.Resources[features[AdjacencyBonusTypes.ADJACENCY_RESOURCE]].Name));\r\n" +
			"    end",
		New: "    -- Already has wonder?\r\n" +
			"    local adjWonder = features[AdjacencyBonusTypes.ADJACENCY_WONDER];\r\n" +
			"    if adjWonder ~= nil then\r\n" +
			"        -- Check if the plot has a wonder (may be BUILDING_* or DISTRICT_WONDER).\r\n" +
			"        canPlace = false;\r\n" +
			"        local wonderInfo = GameInfo.Buildings[adjWonder] or GameInfo.Districts[adjWonder];\r\n" +
			"        if wonderInfo and wonderInfo.Name then\r\n" +
			"            table.insert(reasons, GetCannotPlaceReasonString(wonderInfo.Name));\r\n" +
			"        end\r\n" +
			"    end\r\n" +
			"    -- Already has district?\r\n" +
			"    local adjDistrict = features[AdjacencyBonusTypes.ADJACENCY_DISTRICT];\r\n" +
			"    if adjDistrict and adjDistrict ~= pinSubject.Key then\r\n" +
			"        -- Check if the plot has a district that is different from the pin.\r\n" +
			"        canPlace = false;\r\n" +
			"        local adjDistrictInfo = GameInfo.Districts[adjDistrict];\r\n" +
			"        if adjDistrictInfo and adjDistrictInfo.Name then\r\n" +
			"            table.insert(reasons, GetCannotPlaceReasonString(adjDistrictInfo.Name));\r\n" +
			"        end\r\n" +
			"    end\r\n" +
			"    -- Cannot harvest resource?\r\n" +
			"    local adjResource = features[AdjacencyBonusTypes.ADJACENCY_RESOURCE];\r\n" +
			"    if not CanHarvestResource(adjResource) and not IsCityCenter(pinSubject.Key) then\r\n" +
			"        -- Check if the plot has a resource that cannot be harvested. City center can be placed on not harvestable resources.\r\n" +
			"        canPlace = false;\r\n" +
			"        local adjResourceInfo = adjResource and GameInfo.Resources[adjResource];\r\n" +
			"        if adjResourceInfo and adjResourceInfo.Name then\r\n" +
			"            table.insert(reasons, GetCannotPlaceReasonString(adjResourceInfo.Name));\r\n" +
			"        end\r\n" +
			"    end",
	},
	{
		Old: "    if features[AdjacencyBonusTypes.ADJACENCY_WONDER] and features[AdjacencyBonusTypes.ADJACENCY_WONDER] ~= pinSubject.Key then\r\n" +
			"        -- Check if the plot has a wonder that is different from the pin.\r\n" +
			"        if features[AdjacencyBonusTypes.ADJACENCY_WONDER] ~= \"DISTRICT_WONDER\" and pinSubject.Key ~= \"DISTRICT_WONDER\" then\r\n" +
			"            canPlace = false;\r\n" +
			"            table.insert(reasons, GetCannotPlaceReasonString(GameInfo.Buildings[features[AdjacencyBonusTypes.ADJACENCY_WONDER]].Name));\r\n" +
			"        end\r\n" +
			"    end",
		New: "    local adjWonderW = features[AdjacencyBonusTypes.ADJACENCY_WONDER];\r\n" +
			"    if adjWonderW and adjWonderW ~= pinSubject.Key then\r\n" +
			"        -- Check if the plot has a wonder that is different from the pin.\r\n" +
			"        if adjWonderW ~= \"DISTRICT_WONDER\" and pinSubject.Key ~= \"DISTRICT_WONDER\" then\r\n" +
			"            canPlace = false;\r\n" +
			"            local wonderInfoW = GameInfo.Buildings[adjWonderW] or GameInfo.Districts[adjWonderW];\r\n" +
			"            if wonderInfoW and wonderInfoW.Name then\r\n" +
			"                table.insert(reasons, GetCannotPlaceReasonString(wonderInfoW.Name));\r\n" +
			"            end\r\n" +
			"        end\r\n" +
			"    end",
	},
}

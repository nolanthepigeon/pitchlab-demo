package db

import (
	"database/sql"
	"encoding/json"
)

// Upgrade individual built-in fields only. Preserve operator edits, removed
// packages, prices, points and all existing checkout terms.
func upgradeMembershipCatalog(tx *sql.Tx) error {
	previous := map[string]struct {
		name, badge string
		features    string
	}{
		"pkg_promo_1":    {"新客推广 1 元体验卡", "新客限购1次", `["推广期特惠 ¥1：到账 50 积分（任选 5 个比赛日畅享全站尊享权益）+ 赠 2 次 AI 评估","含负收益护航：5 次用完后若跟随系统优先策略为负收益，自动再赠 1 轮 50 积分（限 1 次）","正收益收官则生成战绩喜报并提示升级正式套餐，每位新用户限购 1 次"]`},
		"pkg_data_month": {"数据会员 · 月卡", "数据畅看", `["30 天免扣积分畅看全站独有进阶数据：AI 四宫格深度解读 + 受注冷热盈亏 + 盘口异动","搭配免费基础阵容、中文伤停出处、主客拆算与自主足球计算器","专注客观数据不含系统荐单；自选方案 AI 评估按次另付（¥5.9/次 或 5 次包 ¥19.9）"]`},
		"pkg_data_year":  {"数据会员 · 年卡", "超值年卡", `["365 天免扣积分畅看全年独有进阶数据（AI 四宫格深度解读 + 受注冷热盈亏 + 盘口异动）","折合每月仅 ¥22.3，额外赠送 5 次永久有效 AI 自选方案评估额度","适合老彩民与自主看盘玩家全年低成本查盘对账"]`},
		"pkg_day":        {"尊享会员 · 1 次卡", "单次体验", `["到账 10 积分（任选 1 个比赛日开启，永不过期）+ 赠 1 次 AI 自定义方案评估","全量解锁：基础与独有数据 + 当日全赛事四玩法 + 双组合 + 三档今日优先策略","含负收益护航：用完若跟随系统优先策略未盈利，自动补赠 10 积分（限 1 次）"]`},
		"pkg_week":       {"尊享会员 · 7 次卡", "主力推荐", `["到账 70 积分（任选 7 个比赛日开启，不看球不扣分、永不过期）+ 赠 5 次 AI 评估","全量解锁当日所有赛事：四玩法 + 双组合 + 保守/稳健/激进今日优先策略","含负收益护航：7 次用完若跟随系统优先策略为负收益，自动补赠 30 积分（限 1 次）"]`},
		"pkg_month":      {"尊享会员 · 30 次卡", "大户尊享", `["到账 300 积分（任选 30 个比赛日开启，永不过期、折合每日仅 ¥8.6）+ 赠 20 次 AI 评估","全站最高权限：四玩法 + 双组合 + 今日优先策略 + 受注冷热盈亏 + AI 四宫格解读","含负收益护航：30 次用完若跟随系统优先策略为负收益，自动补赠 50 积分（限 1 次）"]`},
		"pkg_eval_5":     {"AI 方案评估 5 次包", "按次加购", `["到账 5 次自选方案 AI 可行性深度评估额度（永不过期，折合 ¥3.98/次）","数据会员与自主组串玩家必备，结合量化概率与伤停情报一键诊断风险","单次按需购买原价 ¥5.9，组合加购更划算"]`},
	}
	for _, p := range DefaultPackages() {
		old, ok := previous[p.ID]
		if !ok {
			continue
		}
		features, _ := json.Marshal(p.Features)
		if _, err := tx.Exec(`UPDATE packages SET
			name=CASE WHEN name=? THEN ? ELSE name END,
			badge=CASE WHEN badge=? THEN ? ELSE badge END,
			features_json=CASE WHEN features_json=? THEN ? ELSE features_json END
			WHERE id=? AND (name=? AND name<>?
			OR badge=? AND badge<>? OR features_json=?)`,
			old.name, p.Name, old.badge, p.Badge, old.features, string(features),
			p.ID, old.name, p.Name, old.badge, p.Badge, old.features); err != nil {
			return err
		}
	}
	previousDescription := map[string]string{
		"tier_trial": "新用户默认体验等级，开放基础 AI 研判、系统组合推荐与每日免费自选方案评估。",
		"tier_data":  "面向自主看盘选单彩民，畅看全站基础与独有进阶数据（AI四宫格深度解读、受注冷热盈亏、盘口异动）与自主计算器。",
		"tier_vip":   "全站全权限尊享版，解锁当日全赛事四玩法方案、双组合、三档今日优先策略、AI 四宫格深度解读与受注冷热盈亏。",
	}
	for _, t := range DefaultMembershipTiers() {
		if old, ok := previousDescription[t.ID]; ok {
			if _, err := tx.Exec(`UPDATE membership_tiers SET description=? WHERE id=? AND description=?`, t.Description, t.ID, old); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(`UPDATE membership_tiers SET daily_eval_quota=1 WHERE id='tier_data' AND daily_eval_quota=0`)
	return err
}

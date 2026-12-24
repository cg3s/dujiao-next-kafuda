package gormstore

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strconv"
	"time"
)

type Store struct {
	DB      *gorm.DB
	Secret  string
	Credit  func(*gorm.DB, d.Member) error
	Catalog func(*gorm.DB, uint) (int64, string, error)
	Notify  func(uint, string, string) error
}
type M map[string]any

func ok(v any) (app.Result, error)     { return app.Result{Body: v}, nil }
func fail(e error) (app.Result, error) { return app.Result{}, e }
func lock(db *gorm.DB) *gorm.DB {
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).Session(&gorm.Session{})
}
func nonce() string {
	var b [18]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func (s *Store) sign(k string, x any) string {
	mac := hmac.New(sha256.New, []byte(s.Secret))
	mac.Write([]byte("gb/v1/" + k + "/"))
	_ = json.NewEncoder(mac).Encode(x)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func num(v string) uint           { n, _ := strconv.ParseUint(v, 10, 32); return uint(n) }
func fen(a decimal.Decimal) int64 { return a.Round(2).Shift(2).IntPart() }
func controls(db *gorm.DB) (d.Controls, error) {
	var f d.Controls
	err := db.Where("id = ?", 1).Limit(1).Find(&f).Error
	if f.MineMenuEnabled == nil {
		show := true
		f.MineMenuEnabled = &show
	}
	return f, err
}
func writable(db *gorm.DB) (d.Controls, error) {
	if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&d.Controls{ID: 1}).Error; e != nil {
		return d.Controls{}, e
	}
	return controls(lock(db))
}
func (s *Store) Run(c app.Command) (app.Result, error) {
	if c.Digest == "" {
		return s.route(s.DB, c)
	}
	var out app.Result
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		req := d.Request{ID: app.Hash(fmt.Sprintf("%d:%d:%s", c.Admin, c.User, c.Key)), Digest: c.Digest}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&req)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			var old d.Request
			if e := tx.First(&old, "id = ?", req.ID).Error; e != nil {
				return e
			}
			if old.Digest != c.Digest {
				return d.ErrConflict
			}
			c.ID = old.Resource
			switch c.Op {
			case "observation":
				out = app.Result{Body: M{"ok": true}}
				return nil
			case "reactivate":
				var g d.Group
				if e := tx.Select("id", "expires_at").Where("id=?", old.Resource).Take(&g).Error; e != nil {
					return e
				}
				out = app.Result{Body: reactivated(g)}
				return nil
			case "create", "accept", "visibility":
				c.Op = "mine.get"
			case "controls.update":
				c.Op = "controls"
			case "preferences.update":
				c.Op = "preferences"
			case "case", "resolve.case", "retry":
				c.Op = "details"
			default:
				c.Op = "campaign"
			}
		}
		var e error
		out, e = s.route(tx, c)
		if e != nil {
			return e
		}
		if res.RowsAffected != 0 {
			if m, yes := out.Body.(M); yes && m["id"] != nil {
				return tx.Model(&req).Update("resource", fmt.Sprint(m["id"])).Error
			}
		}
		return nil
	})
	return out, err
}
func (s *Store) route(db *gorm.DB, c app.Command) (app.Result, error) {
	switch c.Op {
	case "metrics":
		if c.Admin == 0 {
			return fail(d.ErrEligibility)
		}
		return s.metrics(db, c)
	case "observation":
		return observeAction(db, c)
	case "controls", "controls.update", "campaign", "campaigns", "save", "edit", "preview", "submit", "decide", "status":
		return s.manage(db, c)
	case "details", "groups", "case", "resolve.case", "retry", "audit", "reconciliation", "export", "reactivations", "reactivate":
		return s.support(db, c)
	case "offers", "resolve", "public", "mine", "mine.get", "accept", "create", "visibility", "eligibility", "preferences", "preferences.update":
		return s.buyer(db, c)
	}
	return fail(d.ErrInvalid)
}
func event(tx *gorm.DB, g d.Group, admin uint, action, reason string) error {
	e := d.Event{GroupID: g.ID, CampaignID: g.CampaignID, AdminID: admin, Action: action, Reason: reason}
	if err := tx.Create(&e).Error; err != nil {
		return err
	}
	if g.ID == "" || action != g.Status {
		return nil
	}
	var members []d.Member
	if err := tx.Where("group_id = ? AND status <> ?", g.ID, "released").Find(&members).Error; err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, m := range members {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&d.Notice{EventID: e.ID, UserID: m.UserID, GroupID: g.ID, Kind: action, NextAt: &now}).Error; err != nil {
			return err
		}
	}
	return nil
}
func saveGroup(tx *gorm.DB, g *d.Group, next, reason string, at time.Time) error {
	changed := next != g.Status || reason != g.Reason
	g.Status, g.Reason, g.Version = next, reason, g.Version+1
	g.NextCheck = at.Add(time.Minute)
	if next == "review" || next == "rewarded" {
		g.NextCheck = at.Add(24 * time.Hour)
		if next == "review" && reason == "PAYMENT_VERIFYING" && g.CaseBy == 0 {
			g.NextCheck = at.Add(5 * time.Minute)
		}
	}
	if next != "open" {
		g.Public = false
	}
	if e := tx.Save(g).Error; e != nil {
		return e
	}
	if changed {
		return event(tx, *g, 0, next, reason)
	}
	return nil
}
func isMissing(e error) bool { return errors.Is(e, gorm.ErrRecordNotFound) }

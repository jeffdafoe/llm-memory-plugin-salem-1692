package pg

import (
	"context"
	"fmt"
	"log"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// WageDebtsRepo reads and writes wage_debt (LLM-1536): the wages of finished jobs that the
// employer could not pay, and has not paid since.
//
// Each checkpoint replaces the whole table, as in change_notice: it is nearly always empty,
// and a debt that was paid must not come back.
type WageDebtsRepo struct {
	pool Pool
}

const loadWageDebtsSQL = `
SELECT labor_id, employer_id, worker_id, coins, goods, since
  FROM wage_debt`

const insertWageDebtSQL = `
INSERT INTO wage_debt (labor_id, employer_id, worker_id, coins, goods, since)
VALUES ($1, $2, $3, $4, $5::jsonb, $6)`

const deleteWageDebtsSQL = `DELETE FROM wage_debt`

const advisoryLockWageDebtsSQL = `SELECT pg_advisory_xact_lock(hashtext('wage_debt_snapshot'), 0)`

// LoadAll loads every saved debt. The world drops one that it cannot use. A row that cannot
// be read here is skipped with a log line, so that it does not stop the start.
func (r *WageDebtsRepo) LoadAll(ctx context.Context) ([]*sim.WageDebt, error) {
	rows, err := r.pool.Query(ctx, loadWageDebtsSQL)
	if err != nil {
		return nil, fmt.Errorf("pg wage_debts LoadAll query: %w", err)
	}
	defer rows.Close()
	var out []*sim.WageDebt
	for rows.Next() {
		var (
			laborID int64
			goods   []byte
			d       sim.WageDebt
		)
		if err := rows.Scan(&laborID, &d.EmployerID, &d.WorkerID, &d.Coins, &goods, &d.Since); err != nil {
			return nil, fmt.Errorf("pg wage_debts LoadAll scan: %w", err)
		}
		// The sign would be lost in the unsigned id, and the next job is numbered after the
		// highest one. 1<<53 is what a number in the log holds exactly.
		if laborID <= 0 || laborID > 1<<53 {
			log.Printf("pg wage_debts LoadAll: skipping a row with labor_id %d", laborID)
			continue
		}
		d.LaborID = sim.LaborID(laborID)
		if d.Goods, err = decodeRewardItems(goods); err != nil {
			log.Printf("pg wage_debts LoadAll: skipping labor_id=%d, its goods cannot be read: %v", laborID, err)
			continue
		}
		out = append(out, &d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg wage_debts LoadAll iter: %w", err)
	}
	return out, nil
}

// SaveSnapshot replaces the table's content inside the checkpoint Tx.
func (r *WageDebtsRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, debts map[sim.LaborID]*sim.WageDebt) error {
	if tx == nil {
		return fmt.Errorf("pg wage_debts SaveSnapshot: nil tx")
	}
	if _, err := tx.Exec(ctx, advisoryLockWageDebtsSQL); err != nil {
		return fmt.Errorf("pg wage_debts SaveSnapshot: advisory lock: %w", err)
	}
	if _, err := tx.Exec(ctx, deleteWageDebtsSQL); err != nil {
		return fmt.Errorf("pg wage_debts SaveSnapshot: delete: %w", err)
	}
	for _, d := range sim.SortedWageDebts(debts, func(*sim.WageDebt) bool { return true }) {
		goods, err := encodeRewardItems(d.Goods)
		if err != nil {
			return fmt.Errorf("pg wage_debts SaveSnapshot: labor_id=%d encode goods: %w", d.LaborID, err)
		}
		if _, err := tx.Exec(ctx, insertWageDebtSQL,
			int64(d.LaborID), string(d.EmployerID), string(d.WorkerID), d.Coins, goods, d.Since,
		); err != nil {
			return fmt.Errorf("pg wage_debts SaveSnapshot: insert labor_id=%d: %w", d.LaborID, err)
		}
	}
	return nil
}

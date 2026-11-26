package weekly

import (
	"fmt"

	"accountant/internal/money"
)

// convertAmount changes an amount in a ledger account's currency into CNY at a
// rate of CNY per one unit of that currency. It uses the monthly side's
// money.Convert, so both round the same way.
func convertAmount(cents int64, rate string) (int64, error) {
	converted, err := money.Convert(cents, rate)
	if err != nil {
		return 0, fmt.Errorf("无法换算成人民币：%w", err)
	}
	return converted, nil
}

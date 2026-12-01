package models

import "fmt"

const dropsPerXRP = 1_000_000

// DropsToXRP formats an amount in drops as XRP with six decimal places.
func DropsToXRP(drops uint64) string {
	return fmt.Sprintf("%d.%06d", drops/dropsPerXRP, drops%dropsPerXRP)
}

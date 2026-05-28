package custom

import (
	"log"
	"os"
	"time"
)

// ReadFile reads file with a 2 seconds slow simulation.
func ReadFile(name string) ([]byte, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	// Simulate slow read
	log.Println("Sleep 2 seconds to simulate slow read")
	time.Sleep(2000 * time.Millisecond)

	return b, nil
}

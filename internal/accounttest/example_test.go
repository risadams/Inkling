package accounttest_test

import (
	"fmt"

	"github.com/risadams/inkling/internal/accounttest"
)

// A test asks the account what it holds, and then asks the code under test the same thing.
func Example() {
	account := accounttest.New(1, accounttest.Small)

	unread := 0
	for message := range account.Messages() {
		if message.Has(accounttest.Inbox) && message.Has(accounttest.Unread) {
			unread++
		}
	}
	fmt.Println(unread == account.Count(accounttest.Inbox).UnreadMessages)

	newest := account.Message(0)
	fmt.Println(newest.Time.Before(accounttest.Now), len(account.Body(0).Text) > len(newest.Snippet))
	// Output:
	// true
	// true true
}

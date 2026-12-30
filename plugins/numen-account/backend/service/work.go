package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/jitter"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/backup"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/chainloop"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/choice"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/identitysetup"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/join"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/linkcourier"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/signin"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/accountwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/backupwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

// Backend answers the methods of the views, each group of them through the handlers of its area.
type Backend struct {
	Subscription   *subscriptionwire.Subscription
	Payments       *subscriptionwire.Payments
	StorePurchases *subscriptionwire.StorePurchases
	Account        *accountwire.Account
	Backup         *backupwire.Backup
}

// chainHealth is the health of the plugin with the log of why a publish of the chain failed.
type chainHealth struct {
	ports.Health
	failures *errorwire.Failures
}

func (h chainHealth) Describe(ctx context.Context, err error) string {
	return h.failures.DescribeHealth(ctx, "publish the chain", err)
}

func newWork(p parts, address string, failures *errorwire.Failures) (*Backend, map[string]func(context.Context) error) {
	hinted := make(chan struct{}, 1)
	wake := func() {
		select {
		case hinted <- struct{}{}:
		default:
		}
	}
	choices := p.data.GetChoices(address)
	choose := choice.NewChoose(choice.Deps{Identity: p.identity, Choices: choices, Wake: wake})
	remote := serveradapter.New(serveradapter.Config{Address: func() string { return address }, HTTP: newHTTPClient(), Now: p.clock.Now})
	signIn := signin.New(signin.Deps{Identity: p.identity, Server: remote, Clock: p.clock, Choices: choices})
	accountSide, subscriptions := serveradapter.NewAccount(remote, signIn), serveradapter.NewSubscriptionAPI(remote, signIn)
	access := serveradapter.NewSubscriptionAccess(subscriptions)
	uses, choosing := subscription.Deps{Subscriptions: access, Choose: nil}, subscription.Deps{Subscriptions: access, Choose: choose}
	accountDeps := accountdata.Deps{Core: p.identity, Identity: p.identity, Challenges: remote, Account: accountSide, Deletion: signIn, Choices: choices, Marks: p.data.GetDeletions(address)}
	backupDeps := backup.Deps{Identity: p.identity, Backups: accountSide}
	purchases := serveradapter.NewStorePurchases(subscriptions)
	backend := &Backend{
		Subscription: subscriptionwire.New(p.identity, subscriptionwire.UseCases{
			Read: subscription.NewReadSubscription(uses), List: subscription.NewListPlans(choosing), Change: subscription.NewChangePlan(uses),
			Link: subscription.NewLinkSubscription(choosing), Unlink: subscription.NewUnlinkSubscription(uses),
		}),
		Payments: subscriptionwire.NewPayments(p.identity, subscription.NewCreateCheckout(subscriptions, choose), subscription.NewCreatePortalSession(subscriptions),
			subscription.NewResumeSubscription(serveradapter.NewRenewals(subscriptions))),
		StorePurchases: subscriptionwire.NewStorePurchases(p.identity, subscription.NewPrepareStorePurchase(purchases, choose), subscription.NewReportStorePurchase(purchases, choose),
			subscription.NewRestoreStorePurchase(purchases, choose)),
		Account: accountwire.New(identitysetup.NewGetOrCreate(p.identity)),
		Backup:  backupwire.New(backup.NewReadBackup(backupDeps), backup.NewMarkBackedUp(backupDeps)),
	}
	backend.Account.Use(accountdata.NewReadState(accountDeps), accountdata.NewDeleteCloudData(accountDeps), accountdata.NewExportAccount(accountDeps))
	chainDeps := chaincourier.Deps{Identity: p.identity, Core: p.core, Chain: accountSide, Revokes: accountSide, Choose: choose}
	publish := chaincourier.NewPublish(chainDeps)
	chain := chainloop.NewLoop(chainloop.Deps{
		Publish: publish, Stale: publish, Adopt: chaincourier.NewAdopt(chainDeps), Clock: p.clock, Jitter: jitter.NewSystem(), SignIns: signIn,
		Health: chainHealth{Health: p.health, failures: failures}, Hinted: hinted,
	})
	link := linkcourier.NewCourier(linkcourier.Deps{
		Core: p.core, Relay: serveradapter.NewRelay(remote), Health: p.health, Clock: p.clock, Jitter: jitter.NewSystem(), Server: address,
		IsSameAddress: serveradapter.IsSameAddress, Choose: choose,
	})
	chooseForRestore := choice.NewChoose(choice.Deps{Identity: p.identity, Choices: choices, Wake: nil})
	restore := join.NewWatch(join.NewJoin(join.Deps{Identity: p.identity, Server: remote, Choose: chooseForRestore, Wake: wake, Health: p.health}), p.clock)
	finish := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(accountDeps), p.clock)
	return backend, map[string]func(context.Context) error{
		"chain": chain.Execute, "link": link.Execute, "restore": restore.Execute, "account-deletion": finish.Execute,
	}
}

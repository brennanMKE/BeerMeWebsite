// Command beerme is the beerbeerbeer.me server.
//
//	beerme                       serve (migrates first)
//	beerme migrate               apply migrations and exit
//	beerme import-legacy <dir>   import the old static site at dir
//	beerme attach-image <slug> <YYYY-MM-DD> banner|photo <file> [alt text]
//	                             add an image to an existing event
//	beerme copy-storage <dir>    copy every image from the filesystem store at
//	                             dir to the configured store (S3 when STORAGE_DIR is unset)
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	pstore "github.com/Kolonnade/Poikile/store"
	pfs "github.com/Kolonnade/Poikile/store/fs"
	s3store "github.com/Kolonnade/Poikile/store/s3"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/config"
	"github.com/brennanMKE/BeerMeWebsite/internal/db"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/mcpserver"
	"github.com/brennanMKE/BeerMeWebsite/internal/operations"
	"github.com/brennanMKE/BeerMeWebsite/internal/social"
	"github.com/brennanMKE/BeerMeWebsite/internal/web"
	webdist "github.com/brennanMKE/BeerMeWebsite/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("beerme", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(".env")
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, log); err != nil {
		return err
	}
	store := &locations.Store{Pool: pool}
	prov, err := provider(ctx, cfg)
	if err != nil {
		return err
	}
	as := &assets.Service{Provider: prov, Template: bucket.Baseline(cfg.BaseURL), Prefix: cfg.BucketPrefix,
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Locations: store, Pool: pool}

	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "migrate":
		return nil
	case "import-legacy":
		if len(args) != 2 {
			return errors.New("usage: beerme import-legacy <dir of the old beerbeerbeer.me site>")
		}
		return legacy.Import(ctx, pool, as, args[1], log)
	case "attach-image":
		if len(args) != 5 && len(args) != 6 {
			return errors.New("usage: beerme attach-image <slug> <YYYY-MM-DD> banner|photo <file> [alt text]")
		}
		alt := ""
		if len(args) == 6 {
			alt = args[5]
		}
		if err := legacy.AttachImage(ctx, pool, as, args[1], args[2], args[3], args[4], alt); err != nil {
			return err
		}
		log.Info("image attached", "location", args[1], "date", args[2], "role", args[3], "file", args[4])
		return nil
	case "copy-storage":
		if len(args) != 2 {
			return errors.New("usage: beerme copy-storage <dir of the filesystem store>")
		}
		if cfg.StorageDir != "" {
			return errors.New("copy-storage: unset STORAGE_DIR so the destination is S3")
		}
		src, err := pfs.New(args[1], pfs.Options{Secret: []byte(cfg.CookieKey)})
		if err != nil {
			return err
		}
		res, err := assets.Copy(ctx, pool, src, prov, as)
		if err != nil {
			return err
		}
		log.Info("storage copied", "buckets", res.Buckets, "assets", res.Assets, "objects", res.Objects)
		return nil
	case "", "serve":
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}

	dist, err := fs.Sub(webdist.Dist, "dist")
	if err != nil {
		return err
	}
	site := &api.Site{Store: store, BaseURL: cfg.BaseURL, Now: time.Now}
	signIn := auth.New(cfg, pool, log)
	signIn.Start(ctx)
	keys := &apikeys.Store{Pool: pool}
	// One budget per IP across the public REST API and /mcp, and one per key
	// across /api/v1/admin/ and /admin/mcp.
	deps := &apiv1.Deps{BaseURL: cfg.BaseURL, Keys: keys,
		PublicLimit: apiv1.NewLimiter(apiv1.PublicPerMinute), AdminLimit: apiv1.NewLimiter(apiv1.AdminPerMinute),
		AuthFailLimit: apiv1.NewLimiter(apiv1.AuthFailPerMinute)}
	if cfg.SignInEnabled() {
		deps.Sessions = signIn
	}
	sealer, err := social.NewSealer(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	posts := &social.Service{Pool: pool, Store: store, BaseURL: cfg.BaseURL, Sealer: sealer,
		DryRun: cfg.SocialDryRun, EnvPaused: cfg.SocialPaused, Images: social.AssetImages{Assets: as}, Log: log}
	if sealer == nil {
		log.Warn("social posting is off: ENCRYPTION_KEY is unset")
	}
	if cfg.SocialDryRun {
		log.Info("social posting is a dry run (SOCIAL_DRY_RUN): posts are recorded, not sent")
	}
	if cfg.SocialPaused {
		log.Info("social posting is paused (SOCIAL_PAUSED)")
	}
	go posts.Run(ctx)
	reg, extra := operations.Build(operations.Deps{Site: site, Keys: keys, BaseURL: cfg.BaseURL, Log: log, Social: posts,
		Admin: &admin.Service{Pool: pool, Store: store, Assets: as, BaseURL: cfg.BaseURL, Hooks: posts}}, deps.AuthFailLimit)
	deps.Extra = extra
	srv := &web.Server{Site: site, Assets: as, Dist: dist, BaseURL: cfg.BaseURL, Log: log,
		Auth: signIn, Issuer: cfg.PortikoIssuer,
		API: apiv1.NewRouter(reg, deps), PublicMCP: mcpserver.Public(reg, deps.PublicLimit, log),
		AdminMCP: mcpserver.Admin(reg, deps, log)}
	hs := &http.Server{Addr: cfg.ListenAddr, Handler: srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	log.Info("listening", "addr", cfg.ListenAddr, "base_url", cfg.BaseURL)
	if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// provider builds Poikile's store: a directory in development, an
// S3-compatible endpoint (MinIO), or AWS with the default credential chain.
func provider(ctx context.Context, c *config.Config) (pstore.Provider, error) {
	switch {
	case c.StorageDir != "":
		return pfs.New(c.StorageDir, pfs.Options{Secret: []byte(c.CookieKey)})
	case c.S3Endpoint != "":
		return s3store.FromStatic(c.S3Endpoint, c.S3AccessKey, c.S3SecretKey, s3store.Options{Region: c.S3Region, AllowUnsupported: true})
	default:
		opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(c.S3Region)}
		if c.AWSProfile != "" {
			opts = append(opts, awsconfig.WithSharedConfigProfile(c.AWSProfile))
		}
		cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("aws config: %w", err)
		}
		return s3store.New(awss3.NewFromConfig(cfg), s3store.Options{Region: aws.ToString(&cfg.Region)}), nil
	}
}

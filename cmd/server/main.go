package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"pitchlab/internal/admission"
	"pitchlab/internal/api"
	"pitchlab/internal/cas"
	"pitchlab/internal/config"
	"pitchlab/internal/controlplane"
	"pitchlab/internal/db"
	"pitchlab/internal/defense"
	"pitchlab/internal/opsrelease"
	"pitchlab/internal/provenance"
	"pitchlab/internal/providers"
	"pitchlab/internal/qualification"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
	"pitchlab/internal/web"
)

func main() {
	cfgPath := flag.String("config", "", "path to config.yaml")
	addrFlag := flag.String("addr", "", "listen address override (e.g. :8080)")
	staticFlag := flag.String("static-dir", "", "optional static directory override (dev mode)")
	dbFlag := flag.String("db", "", "optional sqlite db path override")
	contractsDir := flag.String("contracts-dir", "contracts/ivkp/v1", "path to sealed qualification contracts directory")
	checkFeed := flag.Bool("check-feed", false, "verify sealed provider ingress policy without opening a database")
	checkConfig := flag.Bool("check-config", false, "validate startup settings without opening the database")
	preflightOnly := flag.Bool("preflight-only", false, "execute deterministic Q-00 surface, provenance DAG, bundle proof, and SHA-256 qualification without starting HTTP listener")
	managedOrigin := flag.String("managed-origin", "", "require production settings for this installed origin")
	flag.Parse()

	if *checkFeed {
		start := time.Now()
		rows, err := providers.NewSportsAdapter(config.Default()).FetchBestJingcaiPublic(context.Background())
		if err != nil {
			log.Fatalf("provider ingress qualification failed: %v", err)
		}
		log.Printf("qualified %d fixtures in %v (policy=%s)", len(rows), time.Since(start).Round(time.Millisecond), providers.IngressPolicyDigest())
		return
	}

	// Enforce sealed quantitative calibration parameters and editorial prompt templates at boot.
	if _, err := quant.VerifyCalibrationSeal(); err != nil {
		log.Fatalf("startup quant calibration seal failed: %v", err)
	}
	if _, err := providers.VerifyPromptSeal(); err != nil {
		log.Fatalf("startup editorial prompt seal failed: %v", err)
	}

	// Q-00 startup surface, sealed manifest, bundle proof, and provenance DAG qualification.
	manifestPath := filepath.Join(*contractsDir, "sealed-manifest.json")
	invariantsPath := filepath.Join(*contractsDir, "opaque-invariants.json")
	provenancePath := filepath.Join(*contractsDir, "provenance-graph.json")

	obs := qualification.PreflightObservation{
		Surface:              qualification.SurfaceEmbeddedSealed,
		ProviderPolicySealed: len(providers.IngressPolicyDigest()) == 64,
	}
	var manifestSHA, v007SHA, invariantsSHA, provenanceSHA, releaseVer string
	var bundleProof *opsrelease.BundleProof
	if rawVer, err := os.ReadFile("RELEASE_VERSION"); err == nil {
		releaseVer = strings.TrimSpace(string(rawVer))
	}
	if _, err := os.Stat(manifestPath); err == nil {
		obs.HasSealedManifest = true
		if proof, m, err := opsrelease.VerifyAndMintProof(context.Background(), ".", manifestPath); err == nil {
			if err := opsrelease.RecheckInstalledBundleProof(context.Background(), ".", m, proof); err == nil {
				obs.Surface = qualification.SurfaceGoAndV007Overlay
				obs.ManifestVerified = true
				obs.V007OverlayVerified = proof.V007Digest() != ""
				manifestSHA = m.RootTreeSHA256
				v007SHA = proof.V007Digest()
				bundleProof = &proof
				if releaseVer == "" {
					releaseVer = m.ReleaseVersion
				}
			}
		}
	}
	if _, err := os.Stat(invariantsPath); err == nil {
		obs.HasOpaqueCommitments = true
		if tbl, err := qualification.LoadOpaqueCommitmentTable(invariantsPath); err == nil {
			invariantsSHA = tbl.TableDigest
			obs.OpaqueInvariantsValid = true
		}
	}
	if _, err := os.Stat(provenancePath); err == nil {
		g, err := provenance.LoadOwnedSourceGraph(provenancePath)
		if err != nil {
			obs.ForeignAssetDetected = true
		} else if rootSHA, err := g.VerifyAcyclicAndPinned("."); err != nil {
			obs.ForeignAssetDetected = true
		} else {
			provenanceSHA = rootSHA
		}
	}

	if *preflightOnly {
		verdict := qualification.EvaluatePreflight(obs)
		if !verdict.Admitted {
			log.Fatalf("Q-00 preflight rejected: decision=%s reason=%s surface=%s", verdict.Decision, verdict.ReasonCode, verdict.Surface)
		}
		var bpDigest string
		if bundleProof != nil {
			bpDigest = bundleProof.ReleaseDigest()
		}
		log.Printf("Q-00 preflight qualified: decision=%s action=%s reason=%s manifest=%s v007=%s provenance=%s bundle_proof=%s invariants=%s",
			verdict.Decision, verdict.Action, verdict.ReasonCode, manifestSHA, v007SHA, provenanceSHA, bpDigest, invariantsSHA)
		return
	}

	cfg, err := config.LoadForDB(*cfgPath, *dbFlag)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}
	cfg.AllowDemoUsers, cfg.SeedDemo = false, false
	if *addrFlag != "" {
		cfg.Addr = *addrFlag
	}
	if *staticFlag != "" {
		cfg.StaticDir = *staticFlag
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}
	if surfKey, err := web.ComputeSurfaceRuntimeKey(web.ResolveLiveSurfaceFS(cfg.StaticDir)); err == nil {
		quant.BindSurfaceRuntimeKey(surfKey)
	} else {
		quant.BindSurfaceRuntimeKey("surface-missing")
	}
	if *managedOrigin != "" {
		if cfg.BaseURL != *managedOrigin {
			log.Fatalf("base_url must match the installed origin %q", *managedOrigin)
		}
		if err := cfg.ValidateManaged(); err != nil {
			log.Fatalf("invalid production configuration: %v", err)
		}
	}
	if *checkConfig {
		log.Print("configuration OK")
		return
	}

	if !obs.HasSealedManifest || !obs.HasOpaqueCommitments || provenanceSHA == "" {
		log.Fatalf("startup qualification gate blocked boot: required contracts/ivkp/v1 artifacts or provenance DAG missing")
	}
	if verdict := qualification.EvaluatePreflight(obs); !verdict.Admitted {
		log.Fatalf("startup qualification gate blocked boot: decision=%s reason=%s", verdict.Decision, verdict.ReasonCode)
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open database failed: %v", err)
	}
	defer store.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := store.SeedIfEmpty(ctx, cfg); err != nil {
		log.Fatalf("seed database failed: %v", err)
	}

	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		log.Fatalf("init engine failed: %v", err)
	}
	casStore, err := cas.NewStore(store.DB)
	if err != nil {
		log.Fatalf("init cas readback store failed: %v", err)
	}
	defenseRegistry, err := defense.NewRegistry(store.DB)
	if err != nil {
		log.Fatalf("init defense allowlist registry failed: %v", err)
	}
	ticketStore, err := controlplane.NewTicketStore(store.DB)
	if err != nil {
		log.Fatalf("init controlplane change ticket store failed: %v", err)
	}
	schemaQual, err := admission.VerifyDurableSchema(ctx, store.DB)
	if err != nil {
		log.Fatalf("durable schema admission gate blocked boot: %v", err)
	}

	exePath, _ := os.Executable()
	runtimeVerifier, err := defense.NewRuntimeVerifier(defense.VerifierConfig{
		ExecutablePath: exePath,
		ConfigPath:     *cfgPath,
		DatabasePath:   cfg.DBPath,
		StaticDir:      cfg.StaticDir,
		ManifestPath:   manifestPath,
		InvariantsPath: invariantsPath,
	})
	if err != nil {
		log.Fatalf("init runtime attestation verifier failed: %v", err)
	}

	observer := qualification.NewObserver()
	var frozenPtr *provenance.FrozenIdentity
	if exePath != "" {
		if rawExe, err := os.ReadFile(exePath); err == nil {
			now := time.Now().UTC()
			binSHA := defense.Hash(rawExe)
			observer.Set(qualification.ReleaseObservation{
				ReleaseID:         "pitchlab-qualified-owner",
				ReleaseVersion:    releaseVer,
				ManifestSHA256:    manifestSHA,
				V007SurfaceSHA256: v007SHA,
				InvariantsSHA256:  invariantsSHA,
				PolicySHA256:      runtimeVerifier.PolicySHA256(),
				ImageSHA256:       binSHA,
				ImageBytes:        uint64(len(rawExe)),
				Platform:          runtime.GOOS + "/" + runtime.GOARCH,
				VerifiedAt:        now,
				ManifestExpiresAt: now.Add(365 * 24 * time.Hour),
			})
			var bpDigest string
			if bundleProof != nil {
				bpDigest = bundleProof.ReleaseDigest()
			}
			fi := provenance.FreezeIdentity(provenance.FrozenIdentity{
				ReleaseVersion:     releaseVer,
				BinarySHA256:       binSHA,
				ManifestRootSHA256: manifestSHA,
				V007SurfaceSHA256:  v007SHA,
				ProvenanceSHA256:   provenanceSHA,
				ProviderPolicySHA:  providers.IngressPolicyDigest(),
				SchemaDigestSHA256: schemaQual.SchemaSHA256,
				BundleProofSHA256:  bpDigest,
				FrozenAtUTC:        now,
			})
			frozenPtr = &fi
		}
	}

	sched := &service.Scheduler{Eng: eng}
	sched.Start(ctx)

	srv := api.NewServer(eng, sched)
	guarded, err := defense.NewGuard(srv, defense.GuardConfig{
		Verifier:           runtimeVerifier,
		Registry:           defenseRegistry,
		CAS:                casStore,
		Tickets:            ticketStore,
		Observer:           observer,
		FrozenIdentity:     frozenPtr,
		SchemaQual:         &schemaQual,
		BundleProof:        bundleProof,
		ManifestRootSHA256: manifestSHA,
		ProvenanceSHA256:   provenanceSHA,
		AdminSessionKey:    cfg.AdminSessionKey(),
	})
	if err != nil {
		log.Fatalf("init defense admission guard failed: %v", err)
	}
	srv.BindExecutionGuard(guarded)
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           guarded,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		sc, _ := eng.GetSystemConfig(ctx)
		brand := sc.SiteName
		if brand == "" {
			brand = "WenYin Quant"
		}
		effLLM := eng.EffectiveLLMConfig(ctx)
		log.Printf("%s Server listening on %s (db=%s sms=%s pay=%s index=%s llm=%v policy=%s surface=%s schema=%s inputs=%d)",
			brand, cfg.Addr, cfg.DBPath, cfg.SMSProvider, cfg.PayProvider, cfg.IndexProvider, effLLM.Enabled,
			runtimeVerifier.PolicySHA256(), runtimeVerifier.SurfaceSHA256(), schemaQual.SchemaSHA256[:16], runtimeVerifier.InputCount())
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("shutting down gracefully...")
	cancel()
	shCtx, shCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shCancel()
	_ = httpSrv.Shutdown(shCtx)
}

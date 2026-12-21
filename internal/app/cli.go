package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"price-watcher/internal/collector"
	"price-watcher/internal/cookies"
	"price-watcher/internal/imagecache"
	"price-watcher/internal/marketplace"
	"price-watcher/internal/storage"
)

func Main() {
	startInTray, args := parseLaunchArgs(os.Args[1:])
	if len(args) > 0 {
		if err := runCLI(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	Run(startInTray)
}

func parseLaunchArgs(args []string) (bool, []string) {
	if len(args) == 1 && args[0] == "--start-in-tray" {
		return true, nil
	}
	return false, args
}

func runCLI(args []string) error {
	command := args[0]
	if command == "import-cookies" {
		if len(args) != 2 {
			return fmt.Errorf("Использование: price-watcher import-cookies <файл>")
		}
		if err := cookies.Import(args[1]); err != nil {
			return err
		}
		fmt.Println("Cookies импортированы. Следующие замеры будут использовать эту сессию.")
		return nil
	}
	store, err := storage.Open(storage.DefaultDBPath())
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	col := collector.New(store, &collector.MoliFetcher{Timeout: 40 * time.Second})
	col.SetRequestDelay(time.Duration(loadStoredSettings().RequestDelaySeconds) * time.Second)
	if cache, err := imagecache.New(); err == nil {
		col.OnImage = cache.Ensure
	}
	col.OnEvent = func(event collector.Event) {
		if event.Type == "result" {
			if event.Price != nil {
				fmt.Printf("%s: %s\n", event.ProductID, formatMoney(*event.Price))
			} else if event.Error != "" {
				fmt.Printf("%s: %s — %s\n", event.ProductID, event.Status, event.Error)
			} else {
				fmt.Printf("%s: %s\n", event.ProductID, event.Status)
			}
		}
	}

	switch command {
	case "collect":
		if err := col.CollectAll(ctx); err != nil {
			return err
		}
		return nil
	case "add":
		if len(args) != 2 {
			return fmt.Errorf("Использование: price-watcher add <url>")
		}
		product, err := col.AddProduct(ctx, args[1])
		if err != nil {
			return err
		}
		if product.Current != nil {
			fmt.Printf("%s: %s\n", product.ID, formatMoney(product.Current.Cents))
		} else {
			fmt.Printf("%s: %s\n", product.ID, product.LastStatus)
		}
		return nil
	case "list":
		products, err := store.ListProducts(true)
		if err != nil {
			return err
		}
		for _, product := range products {
			name := product.Name
			if name == "" {
				name = "—"
			}
			fmt.Printf("%s  %s  %s\n", product.ID, name, product.URL)
		}
		return nil
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("Использование: price-watcher remove <id>")
		}
		if err := store.RemoveProduct(args[1]); err != nil {
			return err
		}
		fmt.Printf("%s: снят с отслеживания, история сохранена\n", args[1])
		return nil
	case "record":
		if len(args) != 3 {
			return fmt.Errorf("Использование: price-watcher record <id> <цена>")
		}
		cents, err := marketplace.Kopecks(args[2])
		if err != nil {
			return err
		}
		if err := store.RecordManual(args[1], cents, collector.Now()); err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", args[1], formatMoney(cents))
		return nil
	case "report":
		if len(args) != 2 {
			return fmt.Errorf("Использование: price-watcher report <id>")
		}
		return printReport(store, args[1])
	default:
		return fmt.Errorf("Неизвестная команда %q. Доступно: collect, add, list, remove, record, report, import-cookies.", strings.TrimSpace(command))
	}
}

func printReport(store *storage.Store, id string) error {
	product, err := store.GetProduct(id)
	if err != nil {
		return err
	}
	if product.Name != "" {
		fmt.Printf("%s (%s)\n", product.Name, product.ID)
	} else {
		fmt.Println(product.ID)
	}
	if product.LastChecked != nil {
		at := time.Unix(int64(*product.LastChecked), 0)
		fmt.Printf("Последняя попытка: %s — %s\n", at.Format("02.01.2006 15:04"), product.LastStatus)
		if product.LastDetail != "" {
			fmt.Printf("Детали: %s\n", product.LastDetail)
		}
	}
	if product.Current == nil {
		fmt.Println("Успешных замеров пока нет.")
		return nil
	}
	fmt.Printf("Последняя цена: %s (%s)\n", formatMoney(product.Current.Cents), time.Unix(int64(product.Current.Time), 0).Format("02.01.2006 15:04"))
	if product.Minimum != nil {
		fmt.Printf("Минимум: %s (%s)\n", formatMoney(product.Minimum.Cents), time.Unix(int64(product.Minimum.Time), 0).Format("02.01.2006 15:04"))
	}
	return nil
}

func formatMoney(cents int64) string {
	return fmt.Sprintf("%d,%02d ₽", cents/100, cents%100)
}

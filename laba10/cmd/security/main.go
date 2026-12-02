package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"laba10/internal/cryptoutil"
	"laba10/internal/token"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage()
		return nil
	case "hash":
		return runHash(args[1:])
	case "verify":
		return runVerify(args[1:])
	case "aes":
		return runAES(args[1:])
	case "keygen":
		return runKeygen(args[1:])
	case "sign":
		return runSign(args[1:])
	case "verify-sign":
		return runVerifySign(args[1:])
	case "encrypt-asym":
		return runEncryptAsym(args[1:])
	case "decrypt-asym":
		return runDecryptAsym(args[1:])
	case "fingerprint":
		return runFingerprint(args[1:])
	case "jwt":
		return runJWT(args[1:])
	case "demo":
		return runDemo(args[1:])
	default:
		printUsage()
		return fmt.Errorf("неизвестная команда %q", args[0])
	}
}

func printUsage() {
	fmt.Print(`laba10 security toolkit

Хэширование:
  security hash        -algo sha256 -text "hello"       вычислить хэш
  security hash        -algo sha512 -file document.pdf  хэш файла
  security verify      -algo sha256 -text "hello" -hash <hex>   проверить целостность

Симметричное шифрование (AES-256-GCM, ключ из пароля через PBKDF2):
  security aes encrypt -text "секрет" -key "пароль"
  security aes decrypt -ciphertext "<base64>" -key "пароль"

Асимметричное шифрование и подпись (RSA):
  security keygen      -out keys/alice
  security sign        -key keys/alice-private.pem -text "сообщение"
  security verify-sign -key keys/alice-public.pem -text "сообщение" -sig <base64|файл>
  security encrypt-asym -key keys/bob-public.pem -text "сообщение"
  security decrypt-asym -key keys/bob-private.pem -ciphertext <base64|файл>
  security fingerprint  -key keys/alice-public.pem

JWT (для защиты задания 5):
  security jwt -token "<jwt>"                       разобрать claims
  security jwt -token "<jwt>" -secret "<JWT_SECRET>" проверить подпись HS256

Демонстрация передачи подписанных сообщений между двумя сторонами:
  security demo [-keep]

Команды принимают -text, -file или читают данные из stdin.
`)
}

func runHash(args []string) error {
	fs := flag.NewFlagSet("hash", flag.ContinueOnError)
	algo := fs.String("algo", "sha256", "md5 | sha256 | sha512")
	text := fs.String("text", "", "строка для хэширования")
	file := fs.String("file", "", "файл для хэширования")
	if err := fs.Parse(args); err != nil {
		return err
	}

	algorithm, err := cryptoutil.ParseHashAlgorithm(*algo)
	if err != nil {
		return err
	}

	var digest string
	if *file != "" && *text != "" {
		return errors.New("укажите только один из параметров -text или -file")
	}
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			return fmt.Errorf("открыть %s: %w", *file, err)
		}
		defer f.Close()
		digest, err = cryptoutil.HashReader(algorithm, f)
		if err != nil {
			return err
		}
	} else {
		data, err := inputData(*text)
		if err != nil {
			return err
		}
		digest, err = cryptoutil.Hash(algorithm, data)
		if err != nil {
			return err
		}
	}

	fmt.Printf("Алгоритм: %s\nХэш:      %s\n", algorithm, digest)
	return nil
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	algo := fs.String("algo", "sha256", "md5 | sha256 | sha512")
	text := fs.String("text", "", "проверяемая строка")
	file := fs.String("file", "", "проверяемый файл")
	expected := fs.String("hash", "", "ожидаемый хэш в hex")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*expected) == "" {
		return errors.New("параметр -hash обязателен")
	}

	algorithm, err := cryptoutil.ParseHashAlgorithm(*algo)
	if err != nil {
		return err
	}

	var data []byte
	if *file != "" && *text != "" {
		return errors.New("укажите только один из параметров -text или -file")
	}
	if *file != "" {
		data, err = os.ReadFile(*file)
		if err != nil {
			return fmt.Errorf("прочитать %s: %w", *file, err)
		}
	} else {
		data, err = inputData(*text)
		if err != nil {
			return err
		}
	}

	ok, err := cryptoutil.VerifyHash(algorithm, data, *expected)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("ЦЕЛОСТНОСТЬ НАРУШЕНА: хэш не совпадает с данными.")
		return errors.New("проверка целостности не пройдена")
	}
	fmt.Println("ЦЕЛОСТНОСТЬ ПОДТВЕРЖДЕНА: хэш соответствует данным.")
	return nil
}

func runAES(args []string) error {
	if len(args) == 0 {
		return errors.New("использование: security aes encrypt|decrypt ...")
	}
	switch args[0] {
	case "encrypt":
		return runAESEncrypt(args[1:])
	case "decrypt":
		return runAESDecrypt(args[1:])
	default:
		return fmt.Errorf("неизвестная AES-команда %q (encrypt или decrypt)", args[0])
	}
}

func runAESEncrypt(args []string) error {
	fs := flag.NewFlagSet("aes encrypt", flag.ContinueOnError)
	text := fs.String("text", "", "открытый текст")
	file := fs.String("file", "", "файл с открытым текстом")
	key := fs.String("key", "", "секретный ключ (пароль)")
	keyFile := fs.String("key-file", "", "файл, первая строка которого — ключ")
	out := fs.String("out", "", "куда сохранить шифротекст (по умолчанию stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	secret, err := secretKey(*key, *keyFile)
	if err != nil {
		return err
	}
	plaintext, err := readInput(*text, *file)
	if err != nil {
		return err
	}
	envelope, err := cryptoutil.EncryptAESGCM(secret, plaintext)
	if err != nil {
		return err
	}
	if *out != "" {
		if err := os.WriteFile(*out, []byte(envelope+"\n"), 0o600); err != nil {
			return fmt.Errorf("записать %s: %w", *out, err)
		}
		fmt.Printf("Шифротекст сохранён в %s\n", *out)
		return nil
	}
	fmt.Println(envelope)
	return nil
}

func runAESDecrypt(args []string) error {
	fs := flag.NewFlagSet("aes decrypt", flag.ContinueOnError)
	ciphertext := fs.String("ciphertext", "", "шифротекст (текстовый конверт)")
	file := fs.String("file", "", "файл с шифротекстом")
	key := fs.String("key", "", "секретный ключ (пароль)")
	keyFile := fs.String("key-file", "", "файл, первая строка которого — ключ")
	if err := fs.Parse(args); err != nil {
		return err
	}

	secret, err := secretKey(*key, *keyFile)
	if err != nil {
		return err
	}
	data, err := readInput(*ciphertext, *file)
	if err != nil {
		return err
	}
	plaintext, err := cryptoutil.DecryptAESGCM(secret, strings.TrimSpace(string(data)))
	if err != nil {
		return err
	}
	if isTerminal(os.Stdout) {
		fmt.Println(string(plaintext))
		return nil
	}
	_, err = os.Stdout.Write(plaintext)
	return err
}

func runKeygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	out := fs.String("out", "keys/alice", "префикс файлов ключей")
	bits := fs.Int("bits", 2048, "размер ключа RSA")
	if err := fs.Parse(args); err != nil {
		return err
	}

	key, err := cryptoutil.GenerateRSAKeyPair(*bits)
	if err != nil {
		return err
	}
	privatePath, publicPath, err := cryptoutil.SaveKeyPair(*out, key)
	if err != nil {
		return err
	}
	fingerprint, err := cryptoutil.Fingerprint(&key.PublicKey)
	if err != nil {
		return err
	}

	fmt.Println("Пара ключей создана:")
	fmt.Printf("  закрытый: %s (права 0600)\n", privatePath)
	fmt.Printf("  открытый: %s\n", publicPath)
	fmt.Printf("  SHA-256 отпечаток: %s\n", fingerprint)
	return nil
}

func runSign(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	keyPath := fs.String("key", "", "закрытый ключ PEM")
	text := fs.String("text", "", "подписываемое сообщение")
	file := fs.String("file", "", "файл с сообщением")
	out := fs.String("out", "", "файл для подписи (base64)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" {
		return errors.New("параметр -key обязателен (закрытый ключ)")
	}

	key, err := cryptoutil.LoadPrivateKey(*keyPath)
	if err != nil {
		return err
	}
	message, err := readInput(*text, *file)
	if err != nil {
		return err
	}
	signature, err := cryptoutil.Sign(key, message)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(signature)

	if *out != "" {
		if err := os.WriteFile(*out, []byte(encoded+"\n"), 0o644); err != nil {
			return fmt.Errorf("записать %s: %w", *out, err)
		}
		fmt.Printf("Подпись (%s) сохранена в %s\n", cryptoutil.SignatureAlgorithm, *out)
		return nil
	}
	fmt.Printf("Алгоритм: %s\nПодпись:  %s\n", cryptoutil.SignatureAlgorithm, encoded)
	return nil
}

func runVerifySign(args []string) error {
	fs := flag.NewFlagSet("verify-sign", flag.ContinueOnError)
	keyPath := fs.String("key", "", "открытый ключ PEM")
	text := fs.String("text", "", "проверяемое сообщение")
	file := fs.String("file", "", "файл с сообщением")
	sig := fs.String("sig", "", "подпись: base64 или путь к файлу")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" {
		return errors.New("параметр -key обязателен (открытый ключ)")
	}
	if *sig == "" {
		return errors.New("параметр -sig обязателен")
	}

	key, err := cryptoutil.LoadPublicKey(*keyPath)
	if err != nil {
		return err
	}
	message, err := readInput(*text, *file)
	if err != nil {
		return err
	}
	signature, err := decodeBase64OrFile(*sig)
	if err != nil {
		return fmt.Errorf("декодировать подпись: %w", err)
	}
	if err := cryptoutil.VerifySignature(key, message, signature); err != nil {
		fmt.Println("ПОДПИСЬ НЕВЕРНА: сообщение изменено или подписано другим ключом.")
		return err
	}
	fmt.Println("ПОДПИСЬ ВЕРНА: сообщение действительно подписано этим ключом.")
	return nil
}

func runEncryptAsym(args []string) error {
	fs := flag.NewFlagSet("encrypt-asym", flag.ContinueOnError)
	keyPath := fs.String("key", "", "открытый ключ получателя PEM")
	text := fs.String("text", "", "сообщение")
	file := fs.String("file", "", "файл с сообщением")
	out := fs.String("out", "", "файл для шифротекста (base64)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" {
		return errors.New("параметр -key обязателен")
	}

	key, err := cryptoutil.LoadPublicKey(*keyPath)
	if err != nil {
		return err
	}
	message, err := readInput(*text, *file)
	if err != nil {
		return err
	}
	envelope, err := cryptoutil.EncryptForPublicKey(key, message)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(envelope)
	if *out != "" {
		if err := os.WriteFile(*out, []byte(encoded+"\n"), 0o600); err != nil {
			return fmt.Errorf("записать %s: %w", *out, err)
		}
		fmt.Printf("Шифротекст сохранён в %s\n", *out)
		return nil
	}
	fmt.Println(encoded)
	return nil
}

func runDecryptAsym(args []string) error {
	fs := flag.NewFlagSet("decrypt-asym", flag.ContinueOnError)
	keyPath := fs.String("key", "", "закрытый ключ получателя PEM")
	ciphertext := fs.String("ciphertext", "", "шифротекст base64 или путь к файлу")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" {
		return errors.New("параметр -key обязателен")
	}
	if *ciphertext == "" {
		return errors.New("параметр -ciphertext обязателен")
	}

	key, err := cryptoutil.LoadPrivateKey(*keyPath)
	if err != nil {
		return err
	}
	envelope, err := decodeBase64OrFile(*ciphertext)
	if err != nil {
		return fmt.Errorf("декодировать шифротекст: %w", err)
	}
	plaintext, err := cryptoutil.DecryptWithPrivateKey(key, envelope)
	if err != nil {
		return err
	}
	fmt.Println(string(plaintext))
	return nil
}

func runFingerprint(args []string) error {
	fs := flag.NewFlagSet("fingerprint", flag.ContinueOnError)
	keyPath := fs.String("key", "", "открытый ключ PEM")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" {
		return errors.New("параметр -key обязателен")
	}
	key, err := cryptoutil.LoadPublicKey(*keyPath)
	if err != nil {
		return err
	}
	fingerprint, err := cryptoutil.Fingerprint(key)
	if err != nil {
		return err
	}
	fmt.Println(fingerprint)
	return nil
}

type jwtClaims struct {
	Subject   int64  `json:"sub"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Issuer    string `json:"iss"`
	TokenID   string `json:"jti"`
	IssuedAt  int64  `json:"iat"`
	NotBefore int64  `json:"nbf"`
	ExpiresAt int64  `json:"exp"`
}

func runJWT(args []string) error {
	fs := flag.NewFlagSet("jwt", flag.ContinueOnError)
	raw := fs.String("token", "", "JWT для разбора")
	secret := fs.String("secret", "", "секрет HS256 для проверки подписи (необязательно)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*raw) == "" {
		return errors.New("параметр -token обязателен")
	}

	parts := strings.Split(strings.TrimSpace(*raw), ".")
	if len(parts) != 3 {
		return errors.New("это не JWT: ожидаются три сегмента, разделённые точкой")
	}

	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return fmt.Errorf("декодировать header: %w", err)
	}
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("декодировать payload: %w", err)
	}

	var header map[string]any
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return fmt.Errorf("разобрать header: %w", err)
	}
	var claims jwtClaims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return fmt.Errorf("разобрать payload: %w", err)
	}

	fmt.Println("Header:")
	fmt.Printf("  alg: %v\n  typ: %v\n", header["alg"], header["typ"])
	fmt.Println("\nPayload (claims):")
	fmt.Printf("  sub   (id):      %d\n", claims.Subject)
	fmt.Printf("  email:           %s\n", claims.Email)
	fmt.Printf("  role:            %s\n", claims.Role)
	fmt.Printf("  iss:             %s\n", claims.Issuer)
	fmt.Printf("  jti:             %s\n", claims.TokenID)
	fmt.Printf("  iat (выдан):     %s\n", formatUnix(claims.IssuedAt))
	fmt.Printf("  nbf (действует): %s\n", formatUnix(claims.NotBefore))
	fmt.Printf("  exp (истекает):  %s\n", formatUnix(claims.ExpiresAt))
	signatureBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("декодировать подпись: %w", err)
	}
	fmt.Printf("\nSignature: %d байт (HMAC-SHA256)\n", len(signatureBytes))

	if *secret == "" {
		fmt.Println("\nПодпись НЕ проверена (передайте -secret, чтобы проверить).")
		return nil
	}

	manager, err := token.NewManager([]byte(*secret), time.Hour)
	if err != nil {
		return err
	}
	verified, err := manager.Parse(*raw)
	if err != nil {
		if errors.Is(err, token.ErrExpiredToken) {
			fmt.Println("\nПодпись корректна, но токен ИСТЁК.")
			return err
		}
		fmt.Println("\nПОДПИСЬ НЕВЕРНА: токен подделан, повреждён или подписан другим секретом.")
		return err
	}
	fmt.Printf("\nПОДПИСЬ ВЕРНА: токен выдан %q, subject=%d, роль=%s, истекает %s.\n",
		verified.Issuer, verified.Subject, verified.Role, formatUnix(verified.ExpiresAt))
	return nil
}

func formatUnix(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04:05 UTC")
}

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	keep := fs.Bool("keep", false, "не удалять временный каталог с ключами")
	dir := fs.String("dir", "", "каталог для ключей (по умолчанию временный)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	workDir := *dir
	if workDir == "" {
		tmp, err := os.MkdirTemp("", "laba10-demo-*")
		if err != nil {
			return fmt.Errorf("создать временный каталог: %w", err)
		}
		workDir = tmp
	}
	if !*keep && *dir == "" {
		defer os.RemoveAll(workDir)
	}

	fmt.Println("=== Демонстрация: Алиса отправляет сообщение Бобу ===")
	fmt.Printf("Рабочий каталог: %s\n\n", workDir)

	aliceKey, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		return err
	}
	bobKey, err := cryptoutil.GenerateRSAKeyPair(2048)
	if err != nil {
		return err
	}
	alicePriv, alicePub, err := cryptoutil.SaveKeyPair(filepath.Join(workDir, "alice"), aliceKey)
	if err != nil {
		return err
	}
	bobPriv, bobPub, err := cryptoutil.SaveKeyPair(filepath.Join(workDir, "bob"), bobKey)
	if err != nil {
		return err
	}
	fmt.Printf("1. Созданы пары ключей:\n   Алиса: %s / %s\n   Боб:   %s / %s\n\n",
		alicePriv, alicePub, bobPriv, bobPub)

	message := []byte("Перевод 1000 RUB от Алисы Бобу. Сумма не подлежит изменению.")
	fmt.Printf("2. Сообщение: %q\n\n", message)

	signature, err := cryptoutil.Sign(aliceKey, message)
	if err != nil {
		return err
	}
	fmt.Printf("3. Алиса подписала сообщение закрытым ключом (%s).\n", cryptoutil.SignatureAlgorithm)
	fmt.Printf("   Подпись (base64): %s...\n\n", shortBase64(signature))

	if err := cryptoutil.VerifySignature(&bobKey.PublicKey, message, signature); err == nil {
		fmt.Println("4. Боб проверил подпись открытым ключом Боба: ВЕРНА — но это не тот ключ!")
	} else {
		fmt.Println("4. Боб проверил подпись открытым ключом Боба: отклонена (ожидаемо, ключ чужой).")
	}
	if err := cryptoutil.VerifySignature(&aliceKey.PublicKey, message, signature); err != nil {
		return err
	}
	fmt.Print("   Боб проверил подпись открытым ключом Алисы: ВЕРНА.\n\n")

	tampered := append([]byte(nil), message...)
	tampered[0] = 'X'
	if err := cryptoutil.VerifySignature(&aliceKey.PublicKey, tampered, signature); err == nil {
		return errors.New("изменённое сообщение прошло проверку подписи")
	}
	fmt.Print("5. Сообщение изменено в пути — проверка подписи отклонила его.\n\n")

	secret := []byte("Пароль от сейфа: 1234")
	envelope, err := cryptoutil.EncryptForPublicKey(&bobKey.PublicKey, secret)
	if err != nil {
		return err
	}
	fmt.Printf("6. Алиса зашифровала секрет открытым ключом Боба:\n   %s...\n\n", shortBase64(envelope))

	decrypted, err := cryptoutil.DecryptWithPrivateKey(bobKey, envelope)
	if err != nil {
		return err
	}
	fmt.Printf("7. Боб расшифровал сообщение закрытым ключом: %q\n", decrypted)

	if _, err := cryptoutil.DecryptWithPrivateKey(aliceKey, envelope); err == nil {
		return errors.New("чужой закрытый ключ смог расшифровать сообщение")
	}
	fmt.Println("8. Алиса не смогла расшифровать его своим ключом — шифрование привязано к ключу Боба.")
	fmt.Println("\nДемонстрация завершена.")
	return nil
}

func inputData(text string) ([]byte, error) {
	if text != "" {
		return []byte(text), nil
	}
	return io.ReadAll(os.Stdin)
}

func readInput(text, file string) ([]byte, error) {
	if text != "" && file != "" {
		return nil, errors.New("укажите только один из параметров -text или -file")
	}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("прочитать %s: %w", file, err)
		}
		return data, nil
	}
	if text != "" {
		return []byte(text), nil
	}
	fmt.Fprintln(os.Stderr, "Введите данные (Ctrl+Z/Ctrl+D для завершения):")
	return io.ReadAll(os.Stdin)
}

func secretKey(key, keyFile string) (string, error) {
	if key != "" && keyFile != "" {
		return "", errors.New("укажите только один из параметров -key или -key-file")
	}
	if keyFile != "" {
		data, err := os.ReadFile(keyFile)
		if err != nil {
			return "", fmt.Errorf("прочитать ключ %s: %w", keyFile, err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	if key == "" {
		return "", errors.New("параметр -key обязателен")
	}
	return key, nil
}

func decodeBase64OrFile(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("пустое значение")
	}
	if _, err := os.Stat(value); err == nil {
		data, err := os.ReadFile(value)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(string(data))
	}
	return base64.StdEncoding.DecodeString(value)
}

func shortBase64(data []byte) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	if len(encoded) <= 48 {
		return encoded
	}
	return encoded[:48] + "..."
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

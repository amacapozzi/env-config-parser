package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
)

type EnvConfig struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
	Port        int    `env:"PORT"`
	Debug       bool   `env:"DEBUG"`
}

func main() {
	cfg, err := ParseEnvFile[EnvConfig](".env")
	if err != nil {
		panic(err)
	}
	fmt.Printf("%+v\n", cfg.DatabaseURL)
}

func ParseEnvFile[T any](path string) (T, error) {
	var zero T

	m, err := ReadDotEnv(path)
	if err != nil {
		return zero, err
	}

	var out T
	if err := MapToStruct(&out, m); err != nil {
		return zero, err
	}
	return out, nil
}

func ReadDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := make(map[string]string)
	sc := bufio.NewScanner(f)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)

		val = strings.Trim(val, `"'`)

		out[key] = val
	}

	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func MapToStruct(dst any, env map[string]string) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return errors.New("dst must be a non-nil pointer")
	}

	rv = rv.Elem()
	if rv.Kind() != reflect.Struct {
		return errors.New("dst must point to a struct")
	}

	rt := rv.Type()

	for i := 0; i < rv.NumField(); i++ {
		fieldVal := rv.Field(i)
		fieldType := rt.Field(i)

		// saltar no-exportados
		if fieldType.PkgPath != "" {
			continue
		}

		tag := fieldType.Tag.Get("env")
		if tag == "" {
			continue
		}

		key, opts := parseTag(tag)
		raw, ok := env[key]

		required := opts["required"]
		if !ok {
			if required {
				return fmt.Errorf("missing required env var: %s", key)
			}
			continue
		}

		if !fieldVal.CanSet() {
			continue
		}

		if err := setFromString(fieldVal, raw); err != nil {
			return fmt.Errorf("env %s -> field %s: %w", key, fieldType.Name, err)
		}
	}

	return nil
}

func parseTag(tag string) (key string, opts map[string]bool) {
	opts = map[string]bool{}
	parts := strings.Split(tag, ",")
	key = strings.TrimSpace(parts[0])
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		if p != "" {
			opts[p] = true
		}
	}
	return
}

func setFromString(v reflect.Value, s string) error {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		return setFromString(v.Elem(), s)
	}

	switch v.Kind() {
	case reflect.String:
		v.SetString(s)
		return nil

	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		v.SetBool(b)
		return nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		v.SetInt(n)
		return nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return err
		}
		v.SetUint(n)
		return nil

	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		v.SetFloat(f)
		return nil

	default:
		return fmt.Errorf("unsupported kind: %s", v.Kind())
	}
}

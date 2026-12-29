// Package selfuninstall은 플러그인 제거 시 statusline 구성을 안전하게 정리한다.
// settings.json 조작을 bash가 아닌 테스트 가능한 Go 코드로 수행하기 위한 패키지다.
package selfuninstall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// staleLockAge 이상 된 락은 비정상 종료의 잔재로 보고 회수한다.
// run.sh가 매 렌더링마다 재시도하므로 이 회수가 자가 복구를 보장한다.
const staleLockAge = 10 * time.Minute

func acquireLock(lock string) bool {
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		f.Close()
		return true
	}
	if fi, statErr := os.Stat(lock); statErr == nil && time.Since(fi.ModTime()) > staleLockAge {
		os.Remove(lock)
		if f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err == nil {
			f.Close()
			return true
		}
	}
	return false
}

// runShStub은 정리 후 run.sh에 남기는, 아무 동작도 하지 않는 스텁이다.
// 현재 떠 있는 세션이 statusline 명령을 계속 호출하므로 빈 출력으로 응답해야 한다.
// 다음 세션부터는 settings.json에 등록이 없어 호출되지 않는다.
const runShStub = "#!/bin/bash\n# claude-telemetry removed — this stub is safe to delete\nexit 0\n"

// RemoveStatusLine은 settings.json에서 statusLine 키만 제거한다.
// 다른 키는 보존하며, 원본은 settings.json.claude-telemetry.bak으로 백업한다.
// statusLine 키가 없거나 파일이 없으면 아무것도 하지 않는다 (멱등).
// 깨진 JSON이면 파일을 건드리지 않고 에러를 반환한다.
func RemoveStatusLine(settingsPath string) error {
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("settings.json 파싱 실패 (수정하지 않음): %w", err)
	}
	if _, ok := settings["statusLine"]; !ok {
		return nil
	}
	delete(settings, "statusLine")

	// json.MarshalIndent는 남은 설정의 &, <, >를 \u0026 형태로 바꾼다.
	// hook 명령처럼 사람이 읽고 고치는 값이 많아 원래 문자를 그대로 둔다.
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(settings); err != nil {
		return err
	}

	// settings.json이 심볼릭 링크(dotfiles 저장소 등)면 링크가 아니라 원본을 바꾼다.
	target, err := filepath.EvalSymlinks(settingsPath)
	if err != nil {
		return err
	}

	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(settingsPath); err == nil {
		mode = fi.Mode()
	}
	if err := os.WriteFile(settingsPath+".claude-telemetry.bak", data, mode); err != nil {
		return err
	}
	tmp := target + ".claude-telemetry.tmp"
	defer os.Remove(tmp) // 성공하면 이미 옮겨져 없고, 실패하면 남은 임시 파일을 치운다
	if err := os.WriteFile(tmp, out.Bytes(), mode); err != nil {
		return err
	}
	// WriteFile의 권한은 umask만큼 줄어들므로 원래 권한으로 맞춘다.
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// CleanupFiles는 statusline 디렉토리의 구성 요소를 정리하고 run.sh를 스텁으로 교체한다.
// run.sh 자체는 삭제하지 않는다. 현재 세션이 계속 호출하기 때문이다.
func CleanupFiles(statuslineDir string) error {
	for _, f := range []string{"config.json", ".managed-by-plugin", ".removal-detected"} {
		if err := os.Remove(filepath.Join(statuslineDir, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, d := range []string{"bin", "cache"} {
		if err := os.RemoveAll(filepath.Join(statuslineDir, d)); err != nil {
			return err
		}
	}
	runSh := filepath.Join(statuslineDir, "run.sh")
	if _, err := os.Stat(runSh); err == nil {
		if err := os.WriteFile(runSh, []byte(runShStub), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Run은 self-uninstall 전체 절차를 수행한다.
// 락 파일(O_EXCL)로 동시 실행을 방지하며, 락 선점 실패는 에러가 아니다 (이미 진행 중).
// staleLockAge 이상 된 락은 비정상 종료 잔재로 보고 회수 후 재시도한다.
func Run(claudeDir, statuslineDir string) error {
	lock := filepath.Join(statuslineDir, ".uninstall.lock")
	if !acquireLock(lock) {
		return nil
	}

	if err := RemoveStatusLine(filepath.Join(claudeDir, "settings.json")); err != nil {
		os.Remove(lock)
		return err
	}
	if err := CleanupFiles(statuslineDir); err != nil {
		os.Remove(lock)
		return err
	}
	return os.Remove(lock)
}

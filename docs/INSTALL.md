# Installation Guide

## Quick Install (Recommended)

Download the latest release for your platform from [GitHub Releases](https://github.com/291-Group/LAN-Orangutan/releases).

### Linux

```bash
# Download and extract
wget https://github.com/291-Group/LAN-Orangutan/releases/latest/download/orangutan-linux-amd64.tar.gz
tar xzf orangutan-linux-amd64.tar.gz
chmod +x orangutan-linux-amd64

# Run (use sudo for MAC addresses and vendor info)
sudo ./orangutan-linux-amd64 serve
```

### macOS

With Homebrew (installs nmap for you):

```bash
brew install lan-orangutan
```

Or by hand:

```bash
# Download and extract (Apple Silicon; on an Intel Mac use orangutan-darwin-amd64.tar.gz)
curl -LO https://github.com/291-Group/LAN-Orangutan/releases/latest/download/orangutan-darwin-arm64.tar.gz
tar xzf orangutan-darwin-arm64.tar.gz
chmod +x orangutan-darwin-arm64

# Run (use sudo for MAC addresses and vendor info; on Intel, orangutan-darwin-amd64)
sudo ./orangutan-darwin-arm64 serve
```

### Windows

With Scoop:

```powershell
scoop bucket add 291group https://github.com/291-Group/scoop-bucket
scoop install lan-orangutan
```

Or by hand:

Download `orangutan-windows-amd64.zip` from [GitHub Releases](https://github.com/291-Group/LAN-Orangutan/releases), extract, and run as Administrator.

## Requirements

- **nmap** must be installed:
  - Linux: `sudo apt install nmap` or `sudo dnf install nmap`
  - macOS: `brew install nmap`
  - Windows: Download from [nmap.org](https://nmap.org/download.html)

## Building from Source

Needs Go 1.27.3 or newer.

```bash
git clone https://github.com/291-Group/LAN-Orangutan.git
cd LAN-Orangutan
go build -o orangutan ./cmd/orangutan
```

## Running as a Service

### Linux (systemd)

Create `/etc/systemd/system/lan-orangutan.service`:

```ini
[Unit]
Description=LAN Orangutan Network Discovery
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/orangutan serve
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Then:

```bash
sudo cp orangutan /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl enable lan-orangutan
sudo systemctl start lan-orangutan
```

### macOS (launchd)

Create `~/Library/LaunchAgents/com.291group.lan-orangutan.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.291group.lan-orangutan</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/orangutan</string>
        <string>serve</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
</dict>
</plist>
```

Then:

```bash
cp orangutan /usr/local/bin/
launchctl load ~/Library/LaunchAgents/com.291group.lan-orangutan.plist
```

## Uninstalling

See [Uninstalling](../README.md#uninstalling) in the README for every install method, and where your data folder is.

## Configuration

Config file locations:
- Linux: `~/.config/lan-orangutan/config.ini` or `/etc/lan-orangutan/config.ini` (as root)
- macOS: `~/Library/Application Support/lan-orangutan/config.ini`
- Windows: `%APPDATA%\lan-orangutan\config.ini`

See `config.example.ini` for available options.

## Firewall

Allow port 291 (or your configured port):

```bash
# Linux (ufw)
sudo ufw allow 291/tcp

# Linux (firewalld)
sudo firewall-cmd --add-port=291/tcp --permanent
sudo firewall-cmd --reload
```

## Verify Installation

```bash
orangutan version
orangutan status
curl http://localhost:291/setup
```

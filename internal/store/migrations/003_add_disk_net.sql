ALTER TABLE host_samples ADD COLUMN disk_used_pct REAL NOT NULL DEFAULT 0;
ALTER TABLE host_samples ADD COLUMN net_rx_bytes_per_sec REAL NOT NULL DEFAULT 0;
ALTER TABLE host_samples ADD COLUMN net_tx_bytes_per_sec REAL NOT NULL DEFAULT 0;
ALTER TABLE host_samples ADD COLUMN disk_read_bytes_per_sec REAL NOT NULL DEFAULT 0;
ALTER TABLE host_samples ADD COLUMN disk_write_bytes_per_sec REAL NOT NULL DEFAULT 0;

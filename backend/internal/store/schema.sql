CREATE TABLE IF NOT EXISTS users (
 id CHAR(32) CHARACTER SET ascii PRIMARY KEY,
 email VARCHAR(254) UNIQUE, password_hash VARBINARY(100), display_name VARCHAR(80) NOT NULL DEFAULT '名もなき研究員', created_at DATETIME(6) NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash CHAR(64) CHARACTER SET ascii PRIMARY KEY, user_id CHAR(32) CHARACTER SET ascii NOT NULL,
 csrf CHAR(64) CHARACTER SET ascii NOT NULL, authenticated BOOLEAN NOT NULL DEFAULT FALSE, expires_at DATETIME(6) NOT NULL,
 FOREIGN KEY(user_id) REFERENCES users(id), INDEX(expires_at), INDEX(user_id)
);
CREATE TABLE IF NOT EXISTS rooms (
 id VARCHAR(32) CHARACTER SET ascii PRIMARY KEY, owner_id CHAR(32) CHARACTER SET ascii NULL,
 name VARCHAR(120) NOT NULL, creature_name VARCHAR(80) NOT NULL, description VARCHAR(1200) NOT NULL,
 official BOOLEAN NOT NULL DEFAULT FALSE, state JSON NOT NULL, created_at DATETIME(6) NOT NULL,
 FOREIGN KEY(owner_id) REFERENCES users(id), INDEX(owner_id)
);
CREATE TABLE IF NOT EXISTS participation (
 user_id CHAR(32) CHARACTER SET ascii NOT NULL, room_id VARCHAR(32) CHARACTER SET ascii NOT NULL,
 stock_count INT NOT NULL DEFAULT 4, refill_at DATETIME(6) NULL,
 offer_id CHAR(32) CHARACTER SET ascii NULL, offer JSON NULL, consumed BOOLEAN NOT NULL DEFAULT FALSE,
 PRIMARY KEY(user_id,room_id), FOREIGN KEY(user_id) REFERENCES users(id), FOREIGN KEY(room_id) REFERENCES rooms(id)
);
CREATE TABLE IF NOT EXISTS care_history (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, room_id VARCHAR(32) CHARACTER SET ascii NOT NULL,
 action_id VARCHAR(64) NOT NULL, action_name VARCHAR(100) NOT NULL, reaction VARCHAR(1000) NOT NULL,
 animation VARCHAR(24) NOT NULL, created_at DATETIME(6) NOT NULL,
 FOREIGN KEY(room_id) REFERENCES rooms(id), INDEX(room_id,id)
);
CREATE TABLE IF NOT EXISTS evolution_history (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, room_id VARCHAR(32) CHARACTER SET ascii NOT NULL,
 before_gene JSON NOT NULL, after_gene JSON NOT NULL, description VARCHAR(1000) NOT NULL, observation VARCHAR(1000) NOT NULL,
 total BIGINT UNSIGNED NOT NULL, age_days INT NOT NULL, asset_version INT NOT NULL, renderer_version INT NOT NULL,
 created_at DATETIME(6) NOT NULL, FOREIGN KEY(room_id) REFERENCES rooms(id), INDEX(room_id,id)
);
CREATE TABLE IF NOT EXISTS favorites (
 user_id CHAR(32) CHARACTER SET ascii NOT NULL, room_id VARCHAR(32) CHARACTER SET ascii NOT NULL,
 PRIMARY KEY(user_id,room_id), FOREIGN KEY(user_id) REFERENCES users(id), FOREIGN KEY(room_id) REFERENCES rooms(id)
);
CREATE TABLE IF NOT EXISTS action_definitions (
 id VARCHAR(64) PRIMARY KEY, definition JSON NOT NULL, updated_at DATETIME(6) NOT NULL
);
CREATE TABLE IF NOT EXISTS rate_limits (
 bucket CHAR(64) CHARACTER SET ascii PRIMARY KEY, window_start BIGINT NOT NULL, hits INT NOT NULL,
 INDEX(window_start)
);

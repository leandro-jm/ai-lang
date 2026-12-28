PRAGMA foreign_keys=ON;
PRAGMA journal_mode=WAL;
PRAGMA synchronous=FULL;
BEGIN IMMEDIATE;
CREATE TABLE IF NOT EXISTS tickets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 100),
  site TEXT NOT NULL CHECK(length(site) BETWEEN 1 AND 80),
  priority TEXT NOT NULL CHECK(priority IN ('normal','high')),
  owner TEXT NOT NULL CHECK(length(owner)<=60),
  description TEXT NOT NULL CHECK(length(description)<=1000),
  status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','doing','done')),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  actor TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1 CHECK(version>0),
  archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0,1))
);
CREATE INDEX IF NOT EXISTS active_tickets ON tickets(archived,updated_at DESC,id DESC);
CREATE TABLE IF NOT EXISTS events (
  ticket_id INTEGER NOT NULL REFERENCES tickets(id),
  action TEXT NOT NULL,
  actor TEXT NOT NULL,
  at INTEGER NOT NULL,
  version INTEGER NOT NULL,
  status TEXT NOT NULL,
  owner TEXT NOT NULL,
  priority TEXT NOT NULL,
  title TEXT NOT NULL,
  site TEXT NOT NULL,
  description TEXT NOT NULL,
  PRIMARY KEY(ticket_id,version)
);
CREATE TRIGGER IF NOT EXISTS on_create AFTER INSERT ON tickets BEGIN
  INSERT INTO events VALUES(NEW.id,'create',NEW.actor,NEW.updated_at,NEW.version,NEW.status,NEW.owner,NEW.priority,NEW.title,NEW.site,NEW.description);
END;
CREATE TRIGGER IF NOT EXISTS on_change AFTER UPDATE ON tickets BEGIN
  INSERT INTO events VALUES(NEW.id,CASE NEW.archived WHEN 1 THEN 'archive' ELSE 'update' END,NEW.actor,NEW.updated_at,NEW.version,NEW.status,NEW.owner,NEW.priority,NEW.title,NEW.site,NEW.description);
END;
INSERT OR IGNORE INTO tickets(id,title,site,priority,owner,description,status,created_at,updated_at,actor) VALUES
  (1,'Repaint the staff room','Building C · Ground floor','normal','Ana Lima','Touch up the wall by the door.','done',strftime('%s','now')-95400,strftime('%s','now')-85100,'demo'),
  (2,'Adjust the door closer','Reception','normal','Rui Alves','The front door slams shut.','doing',strftime('%s','now')-6800,strftime('%s','now')-4400,'demo'),
  (3,'Replace the water filter','Kitchen · 2nd floor','normal','Bia Luz','Replace the filter and record the date.','done',strftime('%s','now')-5400,strftime('%s','now')-3800,'demo'),
  (4,'Flickering light','Building A · Hallway','normal','','The light flickers every time someone flips the switch.','open',strftime('%s','now')-2800,strftime('%s','now')-2800,'demo'),
  (5,'Air conditioner not cooling','Meeting room 03','high','Pedro Dias','The control panel lights up, but the room stays warm.','doing',strftime('%s','now')-2300,strftime('%s','now')-1750,'demo'),
  (6,'Replace soap dispensers','Building B · 1st floor','normal','Ana Lima','Install two new dispensers.','doing',strftime('%s','now')-1520,strftime('%s','now')-1380,'demo'),
  (7,'Check the locker door','Locker room · Ground floor','normal','','The key will not turn all the way.','open',strftime('%s','now')-720,strftime('%s','now')-720,'demo'),
  (8,'Leaking pipe','Warehouse 02 · Loading bay 4','high','','Water is pooling by the receiving entrance.','open',strftime('%s','now')-240,strftime('%s','now')-240,'demo');
COMMIT;

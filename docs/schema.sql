-- サロン予約・顧客管理アプリ DB設計(PostgreSQL 17)  2026-12-26時点
-- 金額は税込の円。日時は時差つきで保存し、表示と日付の判定は日本時間。
-- 1つの予約の担当者は1人。店ごとのデータは tenant_id で分ける。

create extension if not exists btree_gist;

-- 1. 店舗
create table tenants (
  id           uuid primary key default gen_random_uuid(),
  slug         text not null,               -- URLに使う店の名前
  name         text not null,
  phone_number text,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  deleted_at   timestamptz
);
create unique index tenants_slug_key on tenants (slug) where deleted_at is null;

-- 2. HPの設定
create table tenant_site_settings (
  tenant_id     uuid primary key references tenants (id),
  template_type text not null,
  mood          text,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);

-- 3. 受付設定
create table tenant_booking_settings (
  tenant_id                  uuid primary key references tenants (id),
  is_staff_selection_enabled boolean not null default false,
  open_time                  time not null default '10:00',
  close_time                 time not null default '19:00',
  closed_weekdays            smallint[] not null default '{0}',  -- 0=日曜
  web_cutoff_hours           int not null default 24 check (web_cutoff_hours >= 0),
  is_customer_change_enabled boolean not null default true,      -- お客様の変更・キャンセル
  change_cutoff_hours        int not null default 24 check (change_cutoff_hours >= 0),
  max_active_reservations    int not null default 2 check (max_active_reservations > 0),
  created_at                 timestamptz not null default now(),
  updated_at                 timestamptz not null default now(),
  check (open_time < close_time),
  check (closed_weekdays <@ '{0,1,2,3,4,5,6}'::smallint[] and cardinality(closed_weekdays) < 7)
);

-- 4. ログインする人(オーナー・スタッフ)
create table users (
  id         uuid primary key default gen_random_uuid(),
  name       text not null,
  email      text not null,
  password   text not null,                 -- ハッシュ化した値
  enabled    boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create unique index users_email_key on users (lower(email)) where deleted_at is null;

-- 5. どの人がどの店に所属するか
create table tenant_users (
  id         uuid primary key default gen_random_uuid(),
  tenant_id  uuid not null references tenants (id),
  user_id    uuid not null references users (id),
  role       text not null check (role in ('owner', 'staff')),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  unique (tenant_id, user_id)               -- 再び所属するときは、同じ行を元に戻す
);

-- 6. 顧客
create table customers (
  id              uuid primary key default gen_random_uuid(),
  tenant_id       uuid not null references tenants (id),
  name_kana       text not null,            -- 「セイ メイ」と空白1つで区切る
  name            text,
  phone_number    text check (phone_number ~ '^[0-9]+$'),  -- 数字だけ
  email           text,
  counseling_note text,
  note            text,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  deleted_at      timestamptz,
  unique (tenant_id, id)
);
create unique index customers_identity_key on customers (tenant_id, phone_number, name_kana)
  where deleted_at is null and phone_number is not null;

-- 7. 担当者
create table staff (
  id         uuid primary key default gen_random_uuid(),
  tenant_id  uuid not null references tenants (id),
  user_id    uuid,                          -- その店舗に所属する人だけを結びつける
  name       text not null,
  profile    text,
  photo_url  text,
  is_active  boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  unique (tenant_id, id),
  foreign key (tenant_id, user_id) references tenant_users (tenant_id, user_id)
);

-- 8. メニュー
create table menus (
  id               uuid primary key default gen_random_uuid(),
  tenant_id        uuid not null references tenants (id),
  name             text not null,
  description      text,
  price            int not null check (price >= 0),
  duration_minutes int not null check (duration_minutes > 0),
  is_active        boolean not null default true,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz,
  unique (tenant_id, id)
);

-- 9. 予約(kind='block' は「予約不可」の時間)
create table reservations (
  id                uuid primary key default gen_random_uuid(),
  tenant_id         uuid not null references tenants (id),
  customer_id       uuid,
  staff_id          uuid not null,
  kind              text not null check (kind in ('booking', 'block')),
  source            text not null check (source in ('web', 'owner')),
  status            text not null check (status in ('confirmed', 'completed', 'cancelled')),
  is_nominated      boolean not null default false,
  start_at          timestamptz not null,
  end_at            timestamptz not null,
  total_price       int not null default 0 check (total_price >= 0),
  guest_name_kana   text,                   -- 予約時に入力された内容の控え
  guest_phone       text,
  guest_email       text,
  contact_method    text check (contact_method in ('email', 'phone')),
  visit_type        text check (visit_type in ('first', 'repeat')),
  request_note      text,
  idempotency_key   text,                   -- 二度押し防止
  integration_key   text,                   -- 将来の外部連携用
  changed_at        timestamptz,
  changed_by        text check (changed_by in ('customer', 'owner')),
  previous_start_at timestamptz,            -- 直前の変更前の日時
  cancelled_at      timestamptz,
  cancelled_by      text check (cancelled_by in ('customer', 'owner')),
  version           int not null default 1, -- 更新のたびに1増やし、古い画面からの上書きを防ぐ
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  deleted_at        timestamptz,
  unique (tenant_id, id),
  check (start_at < end_at),
  -- WEB予約の必須項目
  constraint reservations_web_required check (
    source <> 'web' or (
      kind = 'booking' and idempotency_key is not null
      and guest_name_kana is not null and guest_phone is not null and guest_phone ~ '^[0-9]+$'
      and guest_email is not null and contact_method is not null and visit_type is not null
    )
  ),
  -- 取消の状態と、取消の日時・取消した人を一致させる
  constraint reservations_cancel_state check (
    (status = 'cancelled') = (cancelled_at is not null)
    and (status = 'cancelled') = (cancelled_by is not null)
  ),
  -- 変更の日時・変更した人・直前の日時は必ずそろえる
  constraint reservations_change_state check (
    (changed_at is null) = (changed_by is null)
    and (changed_at is null) = (previous_start_at is null)
  ),
  unique (tenant_id, id, customer_id),       -- 施術記録の顧客を予約と一致させるため
  -- 予約には顧客が必要。「予約不可」は顧客を持たず、来店完了にもできない
  check (
    (kind = 'booking' and customer_id is not null)
    or (kind = 'block' and customer_id is null and status <> 'completed')
  ),
  foreign key (tenant_id, customer_id) references customers (tenant_id, id),
  foreign key (tenant_id, staff_id) references staff (tenant_id, id),
  -- 同じ担当者の時間の重なりをDBでも拒否する
  constraint reservations_no_overlap exclude using gist (
    tenant_id with =, staff_id with =, tstzrange(start_at, end_at) with &&
  ) where (status in ('confirmed', 'completed') and deleted_at is null)
);
create unique index reservations_idempotency_key on reservations (tenant_id, idempotency_key)
  where idempotency_key is not null;
create unique index reservations_integration_key on reservations (tenant_id, integration_key)
  where integration_key is not null and deleted_at is null;
create index reservations_start_idx on reservations (tenant_id, start_at);
create index reservations_customer_idx on reservations (tenant_id, customer_id);

-- 10. 予約の内訳(当時のメニュー名・料金・時間を残す)
create table reservation_items (
  id               uuid primary key default gen_random_uuid(),
  tenant_id        uuid not null references tenants (id),
  reservation_id   uuid not null,
  menu_id          uuid not null,
  menu_name        text not null,
  price            int not null check (price >= 0),
  duration_minutes int not null check (duration_minutes > 0),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz,
  foreign key (tenant_id, reservation_id) references reservations (tenant_id, id),
  foreign key (tenant_id, menu_id) references menus (tenant_id, id)
);
create index reservation_items_reservation_idx on reservation_items (tenant_id, reservation_id);

-- 11. 施術記録(予約なしの手入力もできる)
create table records (
  id             uuid primary key default gen_random_uuid(),
  tenant_id      uuid not null references tenants (id),
  customer_id    uuid not null,
  reservation_id uuid,
  staff_id       uuid,
  visited_on     date not null,
  amount         int check (amount >= 0),   -- 空欄なら将来の売上に入れない
  treatment      text,
  memo           text,
  idempotency_key text,                     -- 手入力の二度押し防止
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  deleted_at     timestamptz,
  unique (tenant_id, id),
  check (reservation_id is not null or idempotency_key is not null),
  foreign key (tenant_id, customer_id) references customers (tenant_id, id),
  -- 予約から作った記録は、予約と同じ顧客に限る
  foreign key (tenant_id, reservation_id, customer_id)
    references reservations (tenant_id, id, customer_id) on update cascade,
  foreign key (tenant_id, staff_id) references staff (tenant_id, id)
);
create unique index records_reservation_key on records (reservation_id)
  where reservation_id is not null and deleted_at is null;
create unique index records_idempotency_key on records (tenant_id, idempotency_key)
  where idempotency_key is not null;
create index records_customer_idx on records (tenant_id, customer_id, visited_on);

-- 12. 施術記録の内訳
create table record_items (
  id               uuid primary key default gen_random_uuid(),
  tenant_id        uuid not null references tenants (id),
  record_id        uuid not null,
  menu_id          uuid,
  menu_name        text not null,
  price            int not null check (price >= 0),
  duration_minutes int not null check (duration_minutes > 0),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz,
  foreign key (tenant_id, record_id) references records (tenant_id, id),
  foreign key (tenant_id, menu_id) references menus (tenant_id, id)
);
create index record_items_record_idx on record_items (tenant_id, record_id);

-- 13. 施術写真(実体は非公開ストレージ)
create table record_photos (
  id           uuid primary key default gen_random_uuid(),
  tenant_id    uuid not null references tenants (id),
  record_id    uuid not null,
  photo_type   text not null check (photo_type in ('before', 'after', 'other')),
  storage_path text not null,               -- 店舗ID/施術記録ID/ファイル名
  sort_order   int not null check (sort_order between 0 and 3),  -- 最大4枚
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  deleted_at   timestamptz,
  check (starts_with(storage_path, tenant_id::text || '/' || record_id::text || '/')),
  foreign key (tenant_id, record_id) references records (tenant_id, id)
);
create unique index record_photos_slot_key on record_photos (record_id, sort_order) where deleted_at is null;
create index record_photos_record_idx on record_photos (tenant_id, record_id);

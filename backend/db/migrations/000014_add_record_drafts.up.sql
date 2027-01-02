alter table treatment_records add column counseling_note text;

-- 施術記録と別の表にするのは、来店回数、施術履歴、売上に混ざらないようにするため
create table treatment_record_drafts (
  id              uuid primary key default gen_random_uuid(),
  tenant_id       uuid not null references tenants (id),
  reservation_id  uuid not null,
  body            jsonb not null,
  idempotency_key text not null,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  unique (tenant_id, reservation_id),
  foreign key (tenant_id, reservation_id) references reservations (tenant_id, id)
);

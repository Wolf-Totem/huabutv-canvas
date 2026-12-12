"""Check the active Huifu provider and optionally close a dedicated unpaid acceptance order."""
import argparse
import json
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'customization'))
from deployment import admin_session, api, deployment_arguments, read_sql


PROVIDERS = {'huifu-aggregate-native': '支付宝', 'huabu-huifu-alipay-overseas': '支付宝（汇付海外）'}


def verify_order(args, cookie):
    oid = json.loads(args.test_order.read_bytes())['id']
    if not re.fullmatch('[a-f0-9]{32}', oid):
        raise ValueError('invalid acceptance order ID')
    row = read_sql(args.postgres_container, f"""
        SELECT id FROM payment_orders WHERE id='{oid}' AND provider_id='{args.provider}'
          AND starts_with(idempotency_key,'acceptance-cancel-') AND status IN ('pending','closing')
          AND credited_at IS NULL AND provider_paid_at IS NULL
    """)
    if row != oid:
        raise ValueError('expected a dedicated unpaid acceptance order for the selected provider')
    balances = "SELECT coalesce(json_agg(t ORDER BY t::text),'[]'::json) FROM credit_accounts t"
    others = f"""SELECT coalesce(json_agg(t ORDER BY id),'[]'::json) FROM
        (SELECT id,status,credited_at,closed_at FROM payment_orders WHERE id<>'{oid}') t"""
    before = [read_sql(args.postgres_container, q) for q in (balances, others)]
    for _ in range(2):
        order = api(args.origin, '/admin/payments/orders/' + oid + '/close', cookie, method='POST')['order']
        if order['id'] != oid or order['status'] not in ('closing', 'closed') or order.get('creditedAt'):
            raise RuntimeError('unexpected close result')
        if order['status'] == 'closed':
            break
    if before != [read_sql(args.postgres_container, q) for q in (balances, others)]:
        raise RuntimeError('balances or unrelated order states changed during acceptance')
    return order['status']


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    deployment_arguments(parser)
    parser.add_argument('--provider', choices=PROVIDERS, default='huabu-huifu-alipay-overseas')
    parser.add_argument('--test-order', type=Path, help='explicitly exercise close on the acceptance order in this JSON file')
    args = parser.parse_args()
    cookie = admin_session()
    providers = api(args.origin, '/payments/providers', cookie)['providers']
    if not any(p['id'] == args.provider and p['name'] == PROVIDERS[args.provider] and
               p['configured'] and p['enabled'] for p in providers):
        raise RuntimeError('selected Huifu provider is missing, disabled or unconfigured')
    result = {'provider': args.provider, 'configured': True}
    if args.test_order:
        result['testOrderStatus'] = verify_order(args, cookie)
    print(json.dumps(result))


if __name__ == '__main__':
    main()

-- One month of payments as CSV, for tax filing: make payments-csv MONTH=2026-12
-- Months follow Kenya time. No names or emails: amounts, dates and country evidence only.
COPY (
    SELECT to_char(paid_at AT TIME ZONE 'Africa/Nairobi', 'YYYY-MM-DD HH24:MI') AS paid_at_nairobi,
           provider, reference, channel, billing_interval, currency,
           round(amount / 100.0, 2)          AS amount,
           round(fees / 100.0, 2)            AS fees,
           round((amount - fees) / 100.0, 2) AS net,
           payment_country, declared_country
    FROM payments
    WHERE paid_at >= ((:'month' || '-01')::timestamp AT TIME ZONE 'Africa/Nairobi')
      AND paid_at <  (((:'month' || '-01')::timestamp + interval '1 month') AT TIME ZONE 'Africa/Nairobi')
    ORDER BY paid_at
) TO STDOUT WITH (FORMAT csv, HEADER);

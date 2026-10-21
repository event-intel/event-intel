"""
Database Seeder for Hackathon Datasets.
Populates company_profiles, company_person_links, and b2b_network_links
from data/*.csv files and pre-calculates top counterparties for each company.
"""

import os
import csv
import logging
from typing import Dict, List
from .etl.database import get_db_connection

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("ml.seeder")


def seed_data(data_dir: str = "data", limit_rows: int = 5000):
    """Считывает CSV-датасеты хакатона и загружает их в базу данных."""
    conn = get_db_connection()

    # Пути к файлам данных
    uid_file = os.path.join(data_dir, "df_Uid_data_hack.csv")
    link_file = os.path.join(data_dir, "df_Fid_Uid_link_hack.csv")
    payment_file = os.path.join(data_dir, "df_Uid_payment_hack.csv")

    if not os.path.exists(uid_file):
        # Проверяем на уровень выше
        data_dir = os.path.join("..", data_dir)
        uid_file = os.path.join(data_dir, "df_Uid_data_hack.csv")
        link_file = os.path.join(data_dir, "df_Fid_Uid_link_hack.csv")
        payment_file = os.path.join(data_dir, "df_Uid_payment_hack.csv")

    # 1. Загрузка платежей для построения графа связей
    counterparty_map: Dict[str, List[str]] = {}
    if os.path.exists(payment_file):
        logger.info(f"Загрузка связей платежей из {payment_file}...")
        with open(payment_file, "r", encoding="utf-8") as f:
            reader = csv.DictReader(f, delimiter=";")
            b2b_records = []
            for i, row in enumerate(reader):
                if i >= limit_rows * 2:
                    break
                payer = row["PAYER"]
                beneficiary = row["BENEFICIARY"]
                pay_amt = float(row.get("PAY_AMT", 0.0) or 0.0)
                pay_cnt = int(float(row.get("PAY_CNT", 0.0) or 0.0))

                b2b_records.append((payer, beneficiary, pay_amt, pay_cnt, "transactional", pay_amt / 1e7))

                if payer not in counterparty_map:
                    counterparty_map[payer] = []
                if beneficiary not in counterparty_map[payer] and len(counterparty_map[payer]) < 10:
                    counterparty_map[payer].append(beneficiary)

            with conn.cursor() as cur:
                cur.executemany("""
                    INSERT INTO b2b_network_links (payer_id, beneficiary_id, pay_amt, pay_cnt, relation_type, normalized_weight)
                    VALUES (%s, %s, %s, %s, %s, %s)
                    ON CONFLICT (payer_id, beneficiary_id) DO NOTHING;
                """, b2b_records)
                conn.commit()
        logger.info("Платежи успешно загружены.")

    # 2. Загрузка связанных физических лиц
    if os.path.exists(link_file):
        logger.info(f"Загрузка связей физлиц из {link_file}...")
        with open(link_file, "r", encoding="utf-8") as f:
            reader = csv.DictReader(f, delimiter=";")
            link_records = []
            for i, row in enumerate(reader):
                if i >= limit_rows:
                    break
                link_records.append((
                    row["SYNTHETIC_F"],
                    row["SYNTHETIC_U"],
                    row.get("CITY_NAME", ""),
                    row.get("RC_NAME", "")
                ))
            with conn.cursor() as cur:
                cur.executemany("""
                    INSERT INTO company_person_links (synthetic_f, synthetic_u, city_name, rc_name)
                    VALUES (%s, %s, %s, %s)
                    ON CONFLICT (synthetic_f, synthetic_u) DO NOTHING;
                """, link_records)
                conn.commit()
        logger.info("Связи физлиц успешно загружены.")

    # 3. Загрузка юридических лиц и профилей компаний
    if os.path.exists(uid_file):
        logger.info(f"Загрузка профилей компаний из {uid_file}...")
        with open(uid_file, "r", encoding="utf-8") as f:
            reader = csv.DictReader(f, delimiter=";")
            company_records = []
            for i, row in enumerate(reader):
                if i >= limit_rows:
                    break

                uid = row["SYNTHETIC_U"]
                top_partners = counterparty_map.get(uid, [])

                company_records.append((
                    uid,
                    row.get("GROUP_ID", ""),
                    row.get("ORG_TYPE", ""),
                    row.get("OKFS_NAME", ""),
                    row.get("COMPANY_AGE_YEARS_GRADATION", ""),
                    row.get("ECO_MARK_LABEL", ""),
                    row.get("MAINOKVED_CODE", ""),
                    row.get("MAINOKVED_NAME", ""),
                    float(row.get("REVENUE_COMPANY", 0.0) or 0.0),
                    row.get("CL_TYPE", ""),
                    float(row.get("CL_PRODUCT_RKO_MARK", 0.0) or 0.0) > 0,
                    float(row.get("CL_PRODUCT_GAR_MARK", 0.0) or 0.0) > 0,
                    float(row.get("CL_PRODUCT_LOA_MARK", 0.0) or 0.0) > 0,
                    float(row.get("CL_PRODUCT_LEA_MARK", 0.0) or 0.0) > 0,
                    float(row.get("CL_PRODUCT_DEP_MARK", 0.0) or 0.0) > 0,
                    float(row.get("CL_PRODUCT_ZPP_MARK", 0.0) or 0.0) > 0,
                    float(row.get("FACTORING_MARK", 0.0) or 0.0) > 0,
                    float(row.get("FTS_FLAG", 0.0) or 0.0) > 0,
                    row.get("FTS_COUNTRY_NAME", ""),
                    float(row.get("NEGATIVEMARK", 0.0) or 0.0) > 0,
                    row.get("AMOUNT_WORKERS_FNS_GRADATION", ""),
                    row.get("CITY", ""),
                    row.get("REGION", ""),
                    top_partners
                ))

            with conn.cursor() as cur:
                cur.executemany("""
                    INSERT INTO company_profiles (
                        synthetic_u, group_id, org_type, okfs_name,
                        company_age_gradation, eco_mark_label, main_okved_code,
                        main_okved_name, revenue_company, cl_type,
                        has_rko, has_guarantee, has_loan, has_leasing,
                        has_deposit, has_salary_project, has_factoring,
                        fts_flag, fts_country_name, negative_mark,
                        workers_fns, city, region, top_counterparty_ids
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (synthetic_u) DO UPDATE SET
                        revenue_company = EXCLUDED.revenue_company,
                        top_counterparty_ids = EXCLUDED.top_counterparty_ids;
                """, company_records)
                conn.commit()
        logger.info(f"Загружено {len(company_records)} профилей компаний.")


if __name__ == "__main__":
    seed_data()

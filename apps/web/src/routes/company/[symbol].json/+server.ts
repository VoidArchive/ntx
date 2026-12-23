import { companyResponse } from '#lib/server/company-response.js';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = ({ params, url }) => companyResponse(params.symbol, url, 'json');

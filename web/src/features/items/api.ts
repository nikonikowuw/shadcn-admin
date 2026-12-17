import { apiClient } from "@/lib/api-client";

export type ItemStatus = "draft" | "active" | "archived";

export interface Item {
  id: string;
  owner_id: string;
  title: string;
  description: string;
  status: ItemStatus;
  created_at: string;
  updated_at: string;
}

export interface PaginationMeta {
  total: number;
  page: number;
  page_size: number;
}

export interface ListItemsResponse {
  items: Item[];
  pagination: PaginationMeta;
}

export interface ListItemsQuery {
  status?: ItemStatus | "";
  keyword?: string;
  sort_by?: "created_at" | "updated_at" | "title" | "status";
  sort_dir?: "asc" | "desc";
  page?: number;
  page_size?: number;
}

export interface CreateItemInput {
  title: string;
  description: string;
  status: ItemStatus;
}

export interface UpdateItemInput {
  title?: string;
  description?: string;
  status?: ItemStatus;
}

export const itemsApi = {
  list: (query: ListItemsQuery) =>
    apiClient.get<ListItemsResponse>("/items", {
      query: {
        status: query.status,
        keyword: query.keyword,
        sort_by: query.sort_by,
        sort_dir: query.sort_dir,
        page: query.page,
        page_size: query.page_size,
      },
    }),
  create: (input: CreateItemInput) => apiClient.post<Item>("/items", input),
  update: (id: string, input: UpdateItemInput) => apiClient.patch<Item>(`/items/${id}`, input),
  delete: (id: string) => apiClient.delete<void>(`/items/${id}`),
};
